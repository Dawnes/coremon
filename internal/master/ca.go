package master

// The Coremon CA: a root certificate of this master that signs the website
// certificate. Users import it once; the yearly renewals and name changes of
// the website certificate need no new import. A name constraint limits it to
// private addresses and the names of this master, so a leaked CA key cannot
// be used for other sites.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	caValidity    = 10 // years
	maxExtraNames = 20
	caCertFile    = "ca.crt"
	caKeyFile     = "ca.key"
	caDownloadAs  = "coremon-ca.crt"
	certNameLimit = 253
)

// Always allowed by the CA, besides the names of this master.
var (
	caBaseDomains = []string{"lan", "local", "home.arpa", "internal", "localhost"}
	caBaseNets    = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "100.64.0.0/10", "fc00::/7", "::1/128"}
	certDNSRe     = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

type certAuthority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func caPaths(dir string) (crt, key string) {
	return filepath.Join(dir, caCertFile), filepath.Join(dir, caKeyFile)
}

// loadCA: the CA of the data directory; nil when it is missing or damaged.
func loadCA(dir string) *certAuthority {
	crt, key := caPaths(dir)
	pair, err := tls.LoadX509KeyPair(crt, key)
	if err != nil {
		return nil
	}
	c, err := x509.ParseCertificate(pair.Certificate[0])
	k, ok := pair.PrivateKey.(*ecdsa.PrivateKey)
	if err != nil || !ok || !c.IsCA {
		return nil
	}
	return &certAuthority{cert: c, key: k}
}

// ensureCA: the CA, created with the given names when there is none.
func ensureCA(dir string, names []string) (*certAuthority, error) {
	if ca := loadCA(dir); ca != nil {
		return ca, nil
	}
	return createCA(dir, names)
}

// createCA: a new CA (replacing the old one) allowing the private ranges and
// the given names.
func createCA(dir string, names []string) (*certAuthority, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	dns, ips := caConstraints(names)
	tpl := &x509.Certificate{
		SerialNumber:                serial,
		Subject:                     pkix.Name{CommonName: strings.Replace(certCN(host), "coremon", "Coremon CA", 1), Organization: []string{"coremon"}},
		NotBefore:                   time.Now().Add(-time.Hour),
		NotAfter:                    time.Now().AddDate(caValidity, 0, 0),
		KeyUsage:                    x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid:       true,
		IsCA:                        true,
		MaxPathLenZero:              true,
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         dns,
		PermittedIPRanges:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	crt, kp := caPaths(dir)
	if err := os.WriteFile(kp+".new", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(crt+".new", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return nil, err
	}
	// A crash between the renames leaves a mismatched pair, which loadCA
	// refuses, so a new CA is made at the next start.
	if err := os.Rename(kp+".new", kp); err != nil {
		return nil, err
	}
	if err := os.Rename(crt+".new", crt); err != nil {
		return nil, err
	}
	c, _ := x509.ParseCertificate(der)
	return &certAuthority{cert: c, key: key}, nil
}

// certSANs: the names of the website certificate: the automatic ones (see
// autoCertNames) plus extra.
func certSANs(extra []string) (dns []string, ips []net.IP) {
	seen := map[string]bool{}
	for _, n := range append(autoCertNames(), extra...) {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		if ip := net.ParseIP(n); ip != nil {
			ips = append(ips, ip)
		} else {
			dns = append(dns, n)
		}
	}
	return
}

// autoCertNames: localhost, the host name and every address of this system.
func autoCertNames() []string {
	out := []string{"localhost"}
	if host, _ := os.Hostname(); host != "" {
		out = append(out, strings.ToLower(host))
	}
	out = append(out, "127.0.0.1", "::1")
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && !ipn.IP.IsLinkLocalUnicast() {
			out = append(out, ipn.IP.String())
		}
	}
	return out
}

// nameDomain: the domain a name falls under, as the CA allows it:
// web.lan.example.org → lan.example.org; example.org and single names stay.
func nameDomain(n string) string {
	n = strings.TrimPrefix(n, "*.")
	if strings.Count(n, ".") >= 2 {
		return n[strings.Index(n, ".")+1:]
	}
	return n
}

func caConstraints(names []string) (dns []string, ips []*net.IPNet) {
	dns = append(dns, caBaseDomains...)
	for _, c := range caBaseNets {
		_, n, _ := net.ParseCIDR(c)
		ips = append(ips, n)
	}
	dnsNames, addrs := certSANs(names)
	for _, n := range dnsNames {
		if !domainAllowed(dns, n) {
			dns = append(dns, nameDomain(n))
		}
	}
	for _, ip := range addrs {
		if !ipAllowed(ips, ip) {
			bits := 128
			if ip.To4() != nil {
				ip, bits = ip.To4(), 32
			}
			ips = append(ips, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	return
}

func domainAllowed(domains []string, n string) bool {
	n = strings.TrimPrefix(n, "*.")
	for _, d := range domains {
		if n == d || strings.HasSuffix(n, "."+d) {
			return true
		}
	}
	return false
}

func ipAllowed(nets []*net.IPNet, ip net.IP) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// uncovered: the names the CA does not allow (browsers would refuse them).
func (ca *certAuthority) uncovered(names []string) []string {
	out := []string{}
	for _, n := range names {
		if ip := net.ParseIP(n); ip != nil {
			if !ipAllowed(ca.cert.PermittedIPRanges, ip) {
				out = append(out, n)
			}
		} else if !domainAllowed(ca.cert.PermittedDNSDomains, n) {
			out = append(out, n)
		}
	}
	return out
}

// cleanCertNames: the extra names as typed (one per line, or separated by
// commas or spaces): lower case, without duplicates and automatic names.
func cleanCertNames(in []string, auto []string) ([]string, error) {
	skip := map[string]bool{}
	for _, a := range auto {
		skip[a] = true
	}
	out := []string{}
	for _, raw := range in {
		for _, n := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' }) {
			n = strings.TrimSuffix(strings.ToLower(n), ".")
			if ip := net.ParseIP(n); ip != nil {
				n = ip.String()
			} else if len(n) > certNameLimit || !certDNSRe.MatchString(n) {
				return nil, fmt.Errorf("%q is not a DNS name or IP address", n)
			}
			if skip[n] {
				continue
			}
			skip[n] = true
			out = append(out, n)
		}
	}
	if len(out) > maxExtraNames {
		return nil, fmt.Errorf("at most %d extra names", maxExtraNames)
	}
	return out, nil
}

// caFingerprint: SHA-256 of the certificate as browsers and systems show it
// (AB:CD:…).
func caFingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

// certView: the names and the CA for Settings → Identity.
func (s *Server) certView() map[string]any {
	s.st.mu.Lock()
	extra := append([]string{}, s.st.st.Settings.CertNames...)
	s.st.mu.Unlock()
	auto := s.autoNames()
	v := map[string]any{"cert_auto": auto, "cert_names": extra}
	if ca := loadCA(s.cfg.DataDir); ca != nil {
		ipr := []string{}
		for _, n := range ca.cert.PermittedIPRanges {
			ipr = append(ipr, n.String())
		}
		v["ca"] = map[string]any{"name": ca.cert.Subject.CommonName, "fingerprint": caFingerprint(ca.cert),
			"from": ca.cert.NotBefore.Unix(), "until": ca.cert.NotAfter.Unix(),
			"domains": ca.cert.PermittedDNSDomains, "ranges": ipr,
			"uncovered": ca.uncovered(append(auto, extra...))}
	}
	return v
}

// autoNames: the automatic names of the website certificate, as listed on
// Settings → Identity: those of this system, --san and the master address.
func (s *Server) autoNames() []string {
	dns, ips := certSANs(s.cfg.SANs)
	out := append([]string{}, dns...)
	for _, ip := range ips {
		out = append(out, ip.String())
	}
	if h := s.masterHost(); h != "" && !contains(out, h) {
		out = append(out, h)
	}
	return out
}

func (s *Server) masterHost() string {
	s.st.mu.Lock()
	mu := s.st.st.Settings.MasterURL
	s.st.mu.Unlock()
	if u, err := url.Parse(mu); err == nil && u.Hostname() != "" {
		h := u.Hostname()
		if ip := net.ParseIP(h); ip != nil {
			return ip.String()
		}
		return strings.ToLower(h)
	}
	return ""
}

// handleCertNames: POST /api/ui/identity/names {names}: stores the extra
// names and issues the website certificate again right away.
func (s *Server) handleCertNames(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Names []string `json:"names"`
	}
	if !readJSON(w, r, &req, 16<<10) {
		return
	}
	names, err := cleanCertNames(req.Names, s.autoNames())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.st.mu.Lock()
	old := s.st.st.Settings.CertNames
	s.st.st.Settings.CertNames = names
	s.st.markDirty()
	s.st.mu.Unlock()
	if err := s.rotateCert(actor(r), clientIP(r)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit.write(actor(r), clientIP(r), "identity.cert_names", "", fmt.Sprintf("extra certificate names %s → %s", listOrNone(old), listOrNone(names)))
	writeJSON(w, s.identityView(true))
}

func listOrNone(l []string) string {
	if len(l) == 0 {
		return "none"
	}
	return strings.Join(l, ", ")
}

// newCA: a new CA for the current names, and a website certificate signed by
// it. Everyone has to import the new CA.
func (s *Server) newCA(actor, ip string) error {
	s.certMu.Lock()
	ca, err := createCA(s.cfg.DataDir, s.certNames())
	s.certMu.Unlock()
	if err != nil {
		return fmt.Errorf("create CA: %w", err)
	}
	s.audit.write(actor, ip, "identity.ca", "", "new Coremon CA "+caFingerprint(ca.cert)[:11]+"…, allows "+strings.Join(ca.cert.PermittedDNSDomains, ", "))
	return s.rotateCert(actor, ip)
}

// handleCADownload: GET /api/ui/identity/ca.crt, for importing it.
func (s *Server) handleCADownload(w http.ResponseWriter, r *http.Request) {
	crt, _ := caPaths(s.cfg.DataDir)
	b, err := os.ReadFile(crt)
	if err != nil {
		http.Error(w, "no CA", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="`+caDownloadAs+`"`)
	w.Write(b)
}
