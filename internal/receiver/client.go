// Package receiver is the network side of the Coremon Receiver, the Windows
// tray app: pairing with a master, the long poll for messages and the state
// kept on the PC.
//
// The app trusts only the master's own Coremon CA. It fetches that CA once,
// unverified, and proves to the master with the pairing code which CA it saw;
// the master proves in its answer that it knows the code too. From then on
// every connection must carry a certificate issued by that CA.
package receiver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"coremon/internal/rcvproto"
)

var ErrUnpaired = errors.New("this Receiver is no longer paired with the master")

// ErrNotVerified: the answer to a pairing did not show that the master knows the code.
var ErrNotVerified = errors.New("Could not verify the master.")

type Msg struct {
	Seq   int64  `json:"seq"`
	At    int64  `json:"at"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Prio  int    `json:"prio"`
	Level string `json:"level"`
	Click string `json:"click,omitempty"`
	Event string `json:"event,omitempty"`
}

type Pairing struct {
	Address string `json:"address"`  // https://host[:port], as entered
	OpenURL string `json:"open_url"` // the master's website, for Open in Coremon
	CA      string `json:"ca"`       // PEM of the master's Coremon CA
	ID      string `json:"id"`
	Token   string `json:"-"`
}

// DefaultPort is the master's port for devices; an address without a port means it.
const DefaultPort = "8444"

// NormAddress turns "host", "host:port" or "https://host[:port]/…" into https://host:port.
func NormAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("enter the address of the Coremon master")
	}
	if ip := net.ParseIP(s); ip != nil && ip.To4() == nil {
		s = "[" + s + "]"
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", errors.New("that is not a valid address")
	}
	if u.Scheme != "https" {
		return "", errors.New("the master address starts with https://")
	}
	port := u.Port()
	if port == "" {
		port = DefaultPort
	} else if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return "", errors.New("that is not a valid port")
	}
	return "https://" + net.JoinHostPort(u.Hostname(), port), nil
}

// ShowAddress is the address as people see it: no https://, and no port when it is 8444.
func ShowAddress(addr string) string {
	h := strings.TrimPrefix(addr, "https://")
	if host, port, err := net.SplitHostPort(h); err == nil && port == DefaultPort {
		return host
	}
	return h
}

func caPool(caPEM string) (*x509.CertPool, []byte, error) {
	p, _ := pem.Decode([]byte(caPEM))
	if p == nil {
		return nil, nil, errors.New("the master sent no CA certificate")
	}
	ca, err := x509.ParseCertificate(p.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("the master's CA certificate: %w", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	return pool, p.Bytes, nil
}

func verifyChain(pool *x509.CertPool, raw [][]byte) error {
	if len(raw) == 0 {
		return errors.New("the master sent no certificate")
	}
	certs := make([]*x509.Certificate, 0, len(raw))
	for _, b := range raw {
		c, err := x509.ParseCertificate(b)
		if err != nil {
			return err
		}
		certs = append(certs, c)
	}
	inter := x509.NewCertPool()
	for _, c := range certs[1:] {
		inter.AddCert(c)
	}
	// No host name check: the master is reached by whatever address the user has.
	_, err := certs[0].Verify(x509.VerifyOptions{Roots: pool, Intermediates: inter, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	if err != nil {
		return errors.New("the master's certificate is not from the Coremon CA this Receiver was paired with")
	}
	return nil
}

func transport(cfg *tls.Config) *http.Transport {
	return &http.Transport{TLSClientConfig: cfg, Proxy: nil, DialContext: (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 90 * time.Second, MaxIdleConns: 2}
}

// Client returns an HTTP client that only talks to a master with a certificate from this CA.
func Client(caPEM string, timeout time.Duration) (*http.Client, error) {
	pool, _, err := caPool(caPEM)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error { return verifyChain(pool, raw) }}
	return &http.Client{Timeout: timeout, Transport: transport(cfg)}, nil
}

func answerErr(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	msg := strings.TrimSpace(string(b))
	if msg == "" || strings.HasPrefix(msg, "<") {
		msg = resp.Status
	}
	return errors.New(msg)
}

func netErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Op == "dial" {
		return errors.New("cannot reach the master at this address")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("the master did not answer in time")
	}
	return err
}

// Pair pairs this PC with the master at address, using a pairing code made in Coremon.
func Pair(ctx context.Context, address, code, host, user, version string) (*Pairing, error) {
	addr, err := NormAddress(address)
	if err != nil {
		return nil, err
	}
	if len(rcvproto.NormCode(code)) != 12 {
		return nil, errors.New("the pairing code has 12 letters and digits, like ABCD-EFGH-JKLM")
	}
	open := &http.Client{Timeout: 15 * time.Second, Transport: transport(&tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12})}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, addr+"/api/receiver/hello", nil)
	resp, err := open.Do(req)
	if err != nil {
		return nil, netErr(err)
	}
	var hello struct {
		CA string `json:"ca"`
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, errors.New("this is not a Coremon master, or its version is too old for the Receiver")
		}
		return nil, answerErr(resp)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&hello)
	var seen [][]byte
	if resp.TLS != nil {
		for _, c := range resp.TLS.PeerCertificates {
			seen = append(seen, c.Raw)
		}
	}
	resp.Body.Close()
	if err != nil {
		return nil, errors.New("this is not a Coremon master")
	}
	pool, der, err := caPool(hello.CA)
	if err != nil {
		return nil, err
	}
	if err := verifyChain(pool, seen); err != nil {
		return nil, errors.New("the master's certificate is not from its own Coremon CA")
	}
	hc, err := Client(hello.CA, 20*time.Second)
	if err != nil {
		return nil, err
	}
	nb := make([]byte, 32)
	if _, err := rand.Read(nb); err != nil {
		return nil, err
	}
	nonce := hex.EncodeToString(nb)
	body, _ := json.Marshal(map[string]string{"proof": rcvproto.Proof(code, der), "nonce": nonce, "host": host, "user": user, "version": version})
	req, _ = http.NewRequestWithContext(ctx, http.MethodPost, addr+"/api/receiver/pair", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err = hc.Do(req)
	if err != nil {
		return nil, netErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, answerErr(resp)
	}
	var out struct {
		ID        string `json:"id"`
		Token     string `json:"token"`
		Confirm   string `json:"confirm"`
		MasterURL string `json:"master_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil || out.Token == "" ||
		!hmac.Equal([]byte(strings.ToLower(out.Confirm)), []byte(rcvproto.Confirm(code, der, nonce, out.ID, out.Token))) {
		return nil, ErrNotVerified
	}
	openURL := out.MasterURL
	if u, err := url.Parse(openURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		openURL = addr
	}
	return &Pairing{Address: addr, OpenURL: openURL, CA: hello.CA, ID: out.ID, Token: out.Token}, nil
}

func authed(ctx context.Context, p *Pairing, method, path string, host, version string) *http.Request {
	req, _ := http.NewRequestWithContext(ctx, method, p.Address+path, nil)
	req.Header.Set("Authorization", "Bearer "+p.Token)
	req.Header.Set("X-Receiver-Version", version)
	req.Header.Set("X-Receiver-Host", host)
	return req
}

type PollResult struct {
	Msgs   []Msg  `json:"msgs"`
	Latest string `json:"receiver"` // newest Receiver the master knows of
	Port   int    `json:"port"`     // TRANSITION-8444: set while this app polls the website port
}

// TryPort is TRANSITION-8444: it polls the master once on another port and
// returns the address with that port when the master answers there.
func TryPort(ctx context.Context, hc *http.Client, p *Pairing, port int, after int64, host, version string) (string, error) {
	u, err := url.Parse(p.Address)
	if err != nil || port < 1 || port > 65535 {
		return "", errors.New("bad address")
	}
	q := *p
	q.Address = "https://" + net.JoinHostPort(u.Hostname(), strconv.Itoa(port))
	if q.Address == p.Address {
		return "", errors.New("same address")
	}
	if _, err := Poll(ctx, hc, &q, after, true, host, version); err != nil {
		return "", err
	}
	return q.Address, nil
}

// Poll waits up to about 50 seconds for messages newer than after; with
// quick the master answers at once (right after a start or a reconnect).
func Poll(ctx context.Context, hc *http.Client, p *Pairing, after int64, quick bool, host, version string) (*PollResult, error) {
	q := "/api/receiver/poll?after=" + strconv.FormatInt(after, 10)
	if quick {
		q += "&wait=0"
	}
	resp, err := hc.Do(authed(ctx, p, http.MethodGet, q, host, version))
	if err != nil {
		return nil, netErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnpaired
	}
	if resp.StatusCode != http.StatusOK {
		return nil, answerErr(resp)
	}
	var out PollResult
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, errors.New("the master gave an unexpected answer")
	}
	return &out, nil
}

// Unpair tells the master to forget this Receiver.
func Unpair(ctx context.Context, hc *http.Client, p *Pairing, host, version string) error {
	resp, err := hc.Do(authed(ctx, p, http.MethodPost, "/api/receiver/unpair", host, version))
	if err != nil {
		return netErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusUnauthorized {
		return answerErr(resp)
	}
	return nil
}
