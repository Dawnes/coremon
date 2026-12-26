package master

// Coremon Receiver: the Windows tray app that receives notifications
// (Settings → Notifications → Receiver). An app pairs once with a one-time
// code and then keeps a long poll open to the master. Messages routed to the
// Receiver endpoint go to every paired app, queued per app for 24 hours (at
// most 100) until it has fetched them.
//
// Trust: the app pins the master's own Coremon CA. At pairing it proves which
// CA it saw with an HMAC keyed with the pairing code, so a connection that is
// intercepted (another CA) cannot pair; the master answers with its own HMAC
// (rcvproto.Confirm), so whoever answers without knowing the code cannot
// become the app's master. Pairing errors say no more than "Pairing failed."

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"coremon/internal/rcvproto"
)

const (
	receiverFileName  = "receivers.json"
	maxReceivers      = 10
	receiverCodeLife  = 10 * time.Minute
	receiverCodeTries = 5
	receiverQueueMax  = 100
	receiverKeep      = 24 * time.Hour
	receiverOnline    = 75 // seconds since the last poll that still count as connected
	receiverSeenSave  = 10 * time.Minute
	receiverCodeChars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var receiverPollWait = 50 * time.Second

var receiverVerRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

type rcvMsg struct {
	Seq   int64  `json:"seq"`
	At    int64  `json:"at"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Prio  int    `json:"prio"`
	Level string `json:"level"` // red (High, Urgent) or amber
	Click string `json:"click,omitempty"`
	Event string `json:"event,omitempty"`
}

type rcvApp struct {
	ID        string   `json:"id"`
	Host      string   `json:"host"`
	User      string   `json:"user"`
	Version   string   `json:"version,omitempty"`
	TokenHash string   `json:"token_hash"`
	Paired    int64    `json:"paired"`
	PairedBy  string   `json:"paired_by"`
	Seen      int64    `json:"seen,omitempty"`
	IP        string   `json:"ip,omitempty"`
	Seq       int64    `json:"seq"`
	Queue     []rcvMsg `json:"queue,omitempty"`
}

type rcvFile struct {
	Apps []*rcvApp `json:"apps"`
}

type rcvCode struct {
	code  string
	until time.Time
	by    string
	tries int
}

type receivers struct {
	mu      sync.Mutex
	path    string
	f       rcvFile
	code    *rcvCode
	wake    map[string]chan struct{}
	polling map[string]int
	saved   time.Time
	frozen  bool // a restore is in progress: the restored file stays
}

func (s *Server) loadReceivers() {
	r := &s.rcv
	r.path = filepath.Join(s.cfg.DataDir, receiverFileName)
	r.wake, r.polling = map[string]chan struct{}{}, map[string]int{}
	if b, err := os.ReadFile(r.path); err == nil {
		json.Unmarshal(b, &r.f)
	}
	r.f.Apps = slices.DeleteFunc(r.f.Apps, func(a *rcvApp) bool { return a == nil || a.ID == "" || a.TokenHash == "" })
}

// forBackup leaves out the waiting messages: they would be old news.
func (r *receivers) forBackup() ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := rcvFile{Apps: []*rcvApp{}}
	for _, a := range r.f.Apps {
		c := *a
		c.Queue = nil
		f.Apps = append(f.Apps, &c)
	}
	return json.Marshal(f)
}

func (r *receivers) save() {
	if r.frozen {
		return
	}
	b, err := json.MarshalIndent(r.f, "", " ")
	if err == nil {
		writeAtomic(r.path, b)
		r.saved = time.Now()
	}
}

func (r *receivers) app(id string) *rcvApp {
	for _, a := range r.f.Apps {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func (r *receivers) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.f.Apps)
}

func (r *receivers) signal(id string) {
	if ch := r.wake[id]; ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (a *rcvApp) prune(now time.Time) {
	cut := now.Add(-receiverKeep).Unix()
	a.Queue = slices.DeleteFunc(a.Queue, func(m rcvMsg) bool { return m.At < cut })
	if n := len(a.Queue) - receiverQueueMax; n > 0 {
		a.Queue = a.Queue[n:]
	}
}

// push hands a message to every paired app; it returns how many.
func (r *receivers) push(m notifyMsg) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	at := m.At
	if at == 0 {
		at = now.Unix()
	}
	for _, a := range r.f.Apps {
		a.Seq++
		a.Queue = append(a.Queue, rcvMsg{Seq: a.Seq, At: at, Title: m.Title, Body: m.Body, Prio: m.Prio, Level: rcvproto.Level(m.Prio), Click: m.Click, Event: m.Event})
		a.prune(now)
		r.signal(a.ID)
	}
	if len(r.f.Apps) > 0 {
		r.save()
	}
	return len(r.f.Apps)
}

func tokenHash(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func (s *Server) caDER() ([]byte, string, error) {
	crt, _ := caPaths(s.cfg.DataDir)
	b, err := os.ReadFile(crt)
	if err != nil {
		return nil, "", err
	}
	p, _ := pem.Decode(b)
	if p == nil {
		return nil, "", errors.New("no CA certificate")
	}
	if _, err := x509.ParseCertificate(p.Bytes); err != nil {
		return nil, "", err
	}
	return p.Bytes, string(b), nil
}

func rcvField(v string, max int) string {
	r := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == 0x2028 || r == 0x2029 {
			return -1
		}
		return r
	}, v)))
	if len(r) > max {
		r = r[:max]
	}
	return string(r)
}

// ---- the app's side ----

func (s *Server) handleReceiverHello(w http.ResponseWriter, r *http.Request) {
	_, caPEM, err := s.caDER()
	if err != nil {
		http.Error(w, "this master has no CA certificate", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, map[string]any{"ca": caPEM, "version": s.cfg.Version})
}

func (s *Server) handleReceiverPair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Proof   string `json:"proof"`
		Nonce   string `json:"nonce"`
		Host    string `json:"host"`
		User    string `json:"user"`
		Version string `json:"version"`
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}
	if !rcvproto.ValidNonce(req.Nonce) {
		http.Error(w, "Pairing failed.", http.StatusBadRequest)
		return
	}
	der, _, err := s.caDER()
	if err != nil {
		http.Error(w, "this master has no CA certificate", http.StatusServiceUnavailable)
		return
	}
	rc := &s.rcv
	rc.mu.Lock()
	c := rc.code
	if c == nil || time.Now().After(c.until) {
		rc.code = nil
		rc.mu.Unlock()
		http.Error(w, "Pairing failed.", http.StatusForbidden)
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(req.Proof)), []byte(rcvproto.Proof(c.code, der))) != 1 {
		c.tries++
		if c.tries >= receiverCodeTries {
			rc.code = nil
		}
		rc.mu.Unlock()
		http.Error(w, "Pairing failed.", http.StatusForbidden)
		return
	}
	if len(rc.f.Apps) >= maxReceivers {
		rc.mu.Unlock()
		http.Error(w, "the master already has 10 paired Receivers: remove one first", http.StatusConflict)
		return
	}
	rc.code = nil
	tok := randHex(32)
	a := &rcvApp{ID: "rc_" + randHex(4), Host: rcvField(req.Host, 64), User: rcvField(req.User, 64), TokenHash: tokenHash(tok),
		Paired: time.Now().Unix(), PairedBy: c.by, Seen: time.Now().Unix(), IP: clientIP(r)}
	if receiverVerRe.MatchString(req.Version) {
		a.Version = req.Version
	}
	if a.Host == "" {
		a.Host = "PC"
	}
	rc.f.Apps = append(rc.f.Apps, a)
	rc.save()
	rc.mu.Unlock()
	s.audit.write(c.by, clientIP(r), "receiver.paired", a.Host, "Coremon Receiver paired: "+a.Host+`\`+a.User)
	writeJSON(w, map[string]any{"id": a.ID, "token": tok, "confirm": rcvproto.Confirm(c.code, der, req.Nonce, a.ID, tok), "master_url": s.receiverWebsite(r)})
}

// receiverWebsite is the website the Receiver's Open Coremon button opens.
func (s *Server) receiverWebsite(r *http.Request) string {
	s.st.mu.Lock()
	u := s.st.st.Settings.MasterURL
	s.st.mu.Unlock()
	if u == "" {
		u = s.derivedURL(r)
	}
	return strings.TrimRight(u, "/")
}

// receiverShowAddress is what to type in the Receiver: the host, with the port
// only when it is not 8444 (the Receiver's own default).
func receiverShowAddress(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return strings.TrimPrefix(u, "https://")
	}
	if port := p.Port(); port != "" && port != defaultOutsidePort {
		return p.Host
	}
	return p.Hostname()
}

// receiverAuth returns the app the bearer token belongs to; it holds rc.mu on success.
func (s *Server) receiverAuth(w http.ResponseWriter, r *http.Request) *rcvApp {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if ok && len(tok) == 64 {
		h := tokenHash(tok)
		s.rcv.mu.Lock()
		for _, a := range s.rcv.f.Apps {
			if subtle.ConstantTimeCompare([]byte(a.TokenHash), []byte(h)) == 1 {
				return a
			}
		}
		s.rcv.mu.Unlock()
	}
	http.Error(w, "this Receiver is not paired with the master (any more)", http.StatusUnauthorized)
	return nil
}

func (s *Server) handleReceiverPoll(w http.ResponseWriter, r *http.Request) {
	rc := &s.rcv
	a := s.receiverAuth(w, r)
	if a == nil {
		return
	}
	id := a.ID
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	changed := false
	if after > a.Seq { // Coremon was restored from a backup: number on from what the app has
		for i := range a.Queue {
			after++
			a.Queue[i].Seq = after
		}
		a.Seq, changed = after, true
	} else if n := len(a.Queue); n > 0 {
		a.Queue = slices.DeleteFunc(a.Queue, func(m rcvMsg) bool { return m.Seq <= after })
		changed = len(a.Queue) != n
	}
	if v := r.Header.Get("X-Receiver-Version"); receiverVerRe.MatchString(v) && v != a.Version {
		a.Version, changed = v, true
	}
	if h := rcvField(r.Header.Get("X-Receiver-Host"), 64); h != "" && h != a.Host {
		a.Host, changed = h, true
	}
	a.Seen, a.IP = time.Now().Unix(), clientIP(r)
	a.prune(time.Now())
	if changed || time.Since(rc.saved) > receiverSeenSave {
		rc.save()
	}
	ch := rc.wake[id]
	if ch == nil {
		ch = make(chan struct{}, 1)
		rc.wake[id] = ch
	}
	rc.polling[id]++
	wait := len(a.Queue) == 0 && r.URL.Query().Get("wait") != "0" // wait=0: the app just (re)connected
	rc.mu.Unlock()
	defer func() {
		rc.mu.Lock()
		if rc.polling[id]--; rc.polling[id] <= 0 {
			delete(rc.polling, id)
		}
		if a := rc.app(id); a != nil {
			a.Seen = time.Now().Unix()
		}
		rc.mu.Unlock()
	}()
	bar, tag := s.healthNow()
	if has := r.URL.Query()["health"]; wait && (len(has) == 0 || has[0] == tag) {
		t, tick := time.NewTimer(receiverPollWait), time.NewTicker(healthEvery)
		for wait {
			select {
			case <-tick.C:
				if b, now := s.healthNow(); now != tag {
					bar, tag = b, now
					wait = false
				}
				continue
			case <-ch:
			case <-t.C:
			case <-r.Context().Done():
			}
			wait = false
		}
		t.Stop()
		tick.Stop()
	}
	rc.mu.Lock()
	a = rc.app(id)
	if a == nil {
		rc.mu.Unlock()
		http.Error(w, "this Receiver was removed in Coremon", http.StatusUnauthorized)
		return
	}
	msgs := append([]rcvMsg{}, a.Queue...)
	rc.mu.Unlock()
	latest := ""
	s.idx.mu.Lock()
	if o := s.idx.rcvOffer; o != nil {
		latest = o.Version
	}
	s.idx.mu.Unlock()
	writeJSON(w, map[string]any{"msgs": msgs, "master": s.cfg.Version, "receiver": latest, "health": bar, "health_tag": tag})
}

func (s *Server) handleReceiverUnpair(w http.ResponseWriter, r *http.Request) {
	rc := &s.rcv
	a := s.receiverAuth(w, r)
	if a == nil {
		return
	}
	who := a.Host + `\` + a.User
	rc.f.Apps = slices.DeleteFunc(rc.f.Apps, func(x *rcvApp) bool { return x == a })
	rc.save()
	rc.signal(a.ID)
	rc.mu.Unlock()
	s.audit.write("receiver", clientIP(r), "receiver.unpaired", a.Host, "Coremon Receiver unpaired itself: "+who)
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleReceiverUpdate(w http.ResponseWriter, r *http.Request) {
	if s.receiverAuth(w, r) == nil {
		return
	}
	s.rcv.mu.Unlock()
	s.idx.mu.Lock()
	o := s.idx.rcvOffer
	s.idx.mu.Unlock()
	if o == nil {
		writeJSON(w, map[string]any{})
		return
	}
	writeJSON(w, map[string]any{"version": o.Version, "url": o.Asset.URL, "size": o.Asset.Size, "sha256": o.Asset.SHA256,
		"signature": o.Asset.Signature})
}

// ---- Coremon's side (admins) ----

type rcvView struct {
	ID        string `json:"id"`
	Host      string `json:"host"`
	User      string `json:"user"`
	Version   string `json:"version"`
	Paired    int64  `json:"paired"`
	PairedBy  string `json:"paired_by"`
	Seen      int64  `json:"seen"`
	IP        string `json:"ip"`
	Connected bool   `json:"connected"`
	Waiting   int    `json:"waiting"`
}

func (s *Server) handleReceiversGet(w http.ResponseWriter, r *http.Request) {
	rc := &s.rcv
	now := time.Now()
	addr := receiverShowAddress(s.baseURL(r))
	rc.mu.Lock()
	apps := []rcvView{}
	for _, a := range rc.f.Apps {
		a.prune(now)
		apps = append(apps, rcvView{ID: a.ID, Host: a.Host, User: a.User, Version: a.Version, Paired: a.Paired, PairedBy: a.PairedBy,
			Seen: a.Seen, IP: a.IP, Connected: rc.polling[a.ID] > 0 || now.Unix()-a.Seen < receiverOnline, Waiting: len(a.Queue)})
	}
	out := map[string]any{"apps": apps, "max": maxReceivers, "address": addr}
	if c := rc.code; c != nil && now.Before(c.until) {
		out["code"], out["code_until"] = fmtCode(c.code), c.until.Unix()
	}
	rc.mu.Unlock()
	s.idx.mu.Lock()
	if o := s.idx.rcvOffer; o != nil {
		out["latest"] = map[string]string{"version": o.Version, "url": o.Asset.URL}
	}
	s.idx.mu.Unlock()
	writeJSON(w, out)
}

func fmtCode(c string) string { return c[0:4] + "-" + c[4:8] + "-" + c[8:12] }

func (s *Server) handleReceiverCode(w http.ResponseWriter, r *http.Request) {
	rc := &s.rcv
	rc.mu.Lock()
	if len(rc.f.Apps) >= maxReceivers {
		rc.mu.Unlock()
		http.Error(w, "10 Receivers are paired already: remove one first", http.StatusConflict)
		return
	}
	b := []byte(randHex(12))
	code := make([]byte, 12)
	for i := range code {
		v, _ := strconv.ParseUint(string(b[i*2:i*2+2]), 16, 8)
		code[i] = receiverCodeChars[v%uint64(len(receiverCodeChars))]
	}
	rc.code = &rcvCode{code: string(code), until: time.Now().Add(receiverCodeLife), by: actor(r)}
	until := rc.code.until.Unix()
	rc.mu.Unlock()
	s.audit.write(actor(r), clientIP(r), "receiver.code", "notifications", "pairing code for a Coremon Receiver created (valid 10 minutes, once)")
	writeJSON(w, map[string]any{"code": fmtCode(string(code)), "code_until": until})
}

func (s *Server) handleReceiverCodeCancel(w http.ResponseWriter, r *http.Request) {
	rc := &s.rcv
	rc.mu.Lock()
	had := rc.code != nil && time.Now().Before(rc.code.until)
	rc.code = nil
	rc.mu.Unlock()
	if had {
		s.audit.write(actor(r), clientIP(r), "receiver.code_cancelled", "notifications", "pairing code for a Coremon Receiver cancelled")
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleReceiverRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &req, 512) {
		return
	}
	rc := &s.rcv
	rc.mu.Lock()
	a := rc.app(req.ID)
	if a == nil {
		rc.mu.Unlock()
		http.Error(w, "unknown Receiver", http.StatusNotFound)
		return
	}
	rc.f.Apps = slices.DeleteFunc(rc.f.Apps, func(x *rcvApp) bool { return x == a })
	rc.save()
	rc.signal(a.ID)
	rc.mu.Unlock()
	s.audit.write(actor(r), clientIP(r), "receiver.removed", a.Host, "Coremon Receiver removed: "+a.Host+`\`+a.User)
	writeJSON(w, map[string]any{"ok": true})
}
