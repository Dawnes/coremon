package master

// Heartbeats ("push" services): a device or job reports to the master by
// calling a secret address, <master URL>/api/push/<secret> (GET or POST, no
// sign-in, no data). The service is up after a call, and down when the next
// one does not come within the expected interval plus the grace, or at once
// when <…>/fail is called. Until the first call it is waiting, not down.
// Optionally only calls from the device's own addresses count (or, for a
// device without an IP address of its own, from the addresses and ranges
// set on the heartbeat). Every call that does not count is answered 403;
// a refused call is remembered (the last one only), never written to the
// audit log. A heartbeat can be added to any device, also a virtual one.

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"coremon/internal/probe"
)

const (
	methodPush       = "push"
	minPushEvery     = 5 * 60
	maxPushEvery     = 7 * 86400
	defaultPushEvery = 3600
	defaultPushGrace = 10
	minPushGrace     = 60
	maxPushIPs       = 5
	pushSecretBytes  = 20
	pushLoopEvery    = 10 * time.Second
	pushBadPerMinute = 10
	defaultPushName  = "Heartbeat"
	pushFailText     = "the fail address was called"
)

// The grace choices: percent of the interval; 0 = 1 minute.
var pushGraces = []int{0, 10, 20, 30, 40, 50}

func (sv *Service) isPush() bool { return sv.Method == methodPush }

// pushGrace: the grace after the interval, in seconds (at least 1 minute).
func (sv *Service) pushGrace() int64 {
	g := int64(sv.Interval) * int64(sv.GracePct) / 100
	return max(g, minPushGrace)
}

// newPush makes a new service a heartbeat with its defaults and a secret.
func (sv *Service) newPush(now time.Time) {
	sv.Method, sv.Secret = methodPush, randHex(pushSecretBytes)
	sv.Interval, sv.GracePct, sv.Retries, sv.Timeout = defaultPushEvery, defaultPushGrace, 0, 0
	sv.Name, sv.PushBase = defaultPushName, now.Unix()
}

// pushView: a heartbeat's settings for the website. The secret is not in
// it: administrators get the addresses from handlePushAddrs.
type pushView struct {
	GracePct  int      `json:"grace_pct"`
	Grace     int64    `json:"grace"` // seconds
	OnlyIP    bool     `json:"only_ip"`
	IPs       []string `json:"ips"`
	Refused   string   `json:"refused,omitempty"` // the last refused call: its address and time
	RefusedAt int64    `json:"refused_at,omitempty"`
}

func (sv *Service) pushView() *pushView {
	ips := sv.IPs
	if ips == nil {
		ips = []string{}
	}
	return &pushView{GracePct: sv.GracePct, Grace: sv.pushGrace(), OnlyIP: sv.OnlyIP, IPs: ips, Refused: sv.Refused, RefusedAt: sv.RefusedAt}
}

// applyPush: the settings of a heartbeat. It stays a heartbeat.
func (req *serviceReq) applyPush(sv *Service) error {
	if (req.Preset != nil && *req.Preset != "") || (req.Method != nil && *req.Method != methodPush) {
		return errors.New("a heartbeat cannot be changed into another check")
	}
	if req.Name != nil {
		n, err := checkName("name", *req.Name, maxServiceName)
		if err != nil {
			return err
		}
		sv.Name = n
	}
	if sv.Name == "" {
		return errors.New("a name is required")
	}
	if req.Interval != nil {
		sv.Interval = *req.Interval
	}
	if sv.Interval < minPushEvery || sv.Interval > maxPushEvery {
		return fmt.Errorf("the expected interval must be %s to %s", pushDur(minPushEvery), pushDur(maxPushEvery))
	}
	if req.GracePct != nil {
		if !containsInt(pushGraces, *req.GracePct) {
			return errors.New("the grace must be 1 minute or 10, 20, 30, 40 or 50% of the interval")
		}
		sv.GracePct = *req.GracePct
	}
	if req.OnlyIP != nil {
		sv.OnlyIP = *req.OnlyIP
	}
	if req.IPs != nil {
		ips, err := pushIPs(*req.IPs)
		if err != nil {
			return err
		}
		sv.IPs = ips
	}
	sv.Preset, sv.Port, sv.Retries, sv.Timeout, sv.Reverse, sv.Greeting = "", 0, 0, 0, false, false
	return nil
}

// pushIPs: addresses and ranges (CIDR), cleaned; at most maxPushIPs.
func pushIPs(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, x := range in {
		x = strings.TrimSpace(x)
		if x == "" {
			continue
		}
		var v string
		if strings.Contains(x, "/") {
			_, n, err := net.ParseCIDR(x)
			if err != nil {
				return nil, fmt.Errorf("%q is not an address range such as 10.0.0.0/24", clip(x, 64))
			}
			v = n.String()
		} else {
			ip := net.ParseIP(x)
			if ip == nil {
				return nil, fmt.Errorf("%q is not an IP address (host names are not allowed)", clip(x, 64))
			}
			v = ip.String()
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	if len(out) > maxPushIPs {
		return nil, fmt.Errorf("at most %d addresses or ranges", maxPushIPs)
	}
	return out, nil
}

// pushNeedsIPs: the device has no IP address of its own to compare with
// (a virtual device, or an agentless device known by a name).
func (d *checkDev) pushNeedsIPs() bool {
	return d.Virtual != nil || (d.Local != nil && probe.IsName(d.Address))
}

// pushPlace: what a heartbeat needs on this device. The address list is
// kept only where the device has no address of its own.
func pushPlace(d *checkDev, sv *Service) error {
	if !d.pushNeedsIPs() {
		sv.IPs = nil
		return nil
	}
	if sv.OnlyIP && len(sv.IPs) == 0 {
		return errors.New("enter at least one IP address or range: this device has no IP address of its own to compare calls with")
	}
	return nil
}

// pushFrom: a call from ip counts for the heartbeat on d. Caller holds s.st.mu.
func (d *checkDev) pushFrom(sv *Service, ip net.IP) bool {
	if !sv.OnlyIP {
		return true
	}
	if ip == nil {
		return false
	}
	same := func(x string) bool {
		y := net.ParseIP(x)
		return y != nil && y.Equal(ip)
	}
	if d.pushNeedsIPs() {
		for _, x := range sv.IPs {
			if _, n, err := net.ParseCIDR(x); err == nil {
				if n.Contains(ip) {
					return true
				}
			} else if same(x) {
				return true
			}
		}
		return false
	}
	if d.Agent != nil {
		for _, x := range agentAddresses(d.Agent) {
			if same(x) {
				return true
			}
		}
	}
	return d.Address != "" && same(d.Address)
}

// activePush: the heartbeats that are not paused.
func (c *Checks) activePush() int {
	n := 0
	for _, sv := range c.Services {
		if sv.isPush() && !sv.Paused {
			n++
		}
	}
	return n
}

func (sv *Service) describePush() string {
	grace := "1 minute"
	if sv.GracePct > 0 {
		grace = fmt.Sprintf("%d%%", sv.GracePct)
	}
	d := fmt.Sprintf("%s heartbeat, expected every %s, grace %s", sv.Name, pushDur(int64(sv.Interval)), grace)
	if sv.OnlyIP {
		d += ", only from the device's addresses"
		if len(sv.IPs) > 0 {
			d += " " + strings.Join(sv.IPs, ", ")
		}
	}
	return d
}

// pushDur: 5 minutes, 1 hour, 1 hour 30 minutes, 2 days.
func pushDur(sec int64) string {
	unit := func(n int64, w string) string {
		if n == 1 {
			return "1 " + w
		}
		return fmt.Sprintf("%d %ss", n, w)
	}
	d, h, m := sec/86400, sec%86400/3600, sec%3600/60
	var parts []string
	if d > 0 {
		parts = append(parts, unit(d, "day"))
	}
	if h > 0 {
		parts = append(parts, unit(h, "hour"))
	}
	if m > 0 || len(parts) == 0 {
		parts = append(parts, unit(m, "minute"))
	}
	return strings.Join(parts, " ")
}

// ---- results ----

// pushBeat: a heartbeat came in. Caller holds s.st.mu.
func (s *Server) pushBeat(sv *Service, now time.Time) {
	t := now.Unix()
	sv.LastCheck, sv.LastOK, sv.Fails, sv.LastError = t, t, 0, ""
	if !sv.Checked || !sv.Up {
		sv.Checked, sv.Up, sv.Since = true, true, t
	}
	sv.Hist = addHist(sv.Hist, true, "", t)
	s.markChecks()
}

// pushDown: the fail address was called, or a heartbeat was missed.
// Caller holds s.st.mu.
func (s *Server) pushDown(sv *Service, why string, now time.Time) {
	t := now.Unix()
	sv.LastCheck, sv.LastError = t, clip(why, 200)
	sv.Fails++
	if !sv.Checked || sv.Up {
		sv.Checked, sv.Up, sv.Since = true, false, t
	}
	sv.Hist = addHist(sv.Hist, false, "", t)
	s.markChecks()
}

// pushMissed: heartbeats past their time are down; while one stays away,
// every further interval counts as another miss (for the history). Not
// before the first heartbeat, not while paused or in maintenance. A master
// that was not running gives every heartbeat a full interval again.
// Caller holds s.st.mu.
func (s *Server) pushMissed(now time.Time) {
	t := now.Unix()
	for _, d := range s.checkDevs() {
		if d.Maint != nil {
			continue
		}
		for _, sv := range d.Services {
			if !sv.isPush() || sv.Paused || sv.LastOK == 0 {
				continue
			}
			base := max(sv.LastOK, sv.PushBase, s.pushStart)
			if t < base+int64(sv.Interval)+sv.pushGrace() {
				continue
			}
			s.pushDown(sv, "no heartbeat since "+time.Unix(sv.LastOK, 0).In(s.zone()).Format("Jan 2 15:04"), now)
			sv.PushBase = t - sv.pushGrace() // the next miss one interval later
		}
	}
}

func (s *Server) pushLoop(stop <-chan struct{}) {
	t := time.NewTicker(pushLoopEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			s.st.mu.Lock()
			s.pushMissed(now)
			s.st.mu.Unlock()
		}
	}
}

// pushFresh: after maintenance, every heartbeat of d gets a full interval.
// Caller holds s.st.mu.
func pushFresh(d *checkDev, now time.Time) {
	if d == nil {
		return
	}
	for _, sv := range d.Services {
		if sv.isPush() {
			sv.PushBase = now.Unix()
		}
	}
}

// ---- the addresses ----

// pushGuard: addresses that called unknown heartbeat addresses. After
// pushBadPerMinute of those within a minute, every call from that address
// is refused for the rest of the minute, without looking.
type pushGuard struct {
	mu  sync.Mutex
	bad map[string]*pushBad
}

type pushBad struct {
	n     int
	start int64
}

func (g *pushGuard) blocked(ip string, now int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	b := g.bad[ip]
	return b != nil && now-b.start < 60 && b.n >= pushBadPerMinute
}

func (g *pushGuard) note(ip string, now int64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.bad == nil {
		g.bad = map[string]*pushBad{}
	}
	if len(g.bad) > 10000 {
		for k, b := range g.bad {
			if now-b.start >= 60 {
				delete(g.bad, k)
			}
		}
	}
	b := g.bad[ip]
	if b == nil || now-b.start >= 60 {
		b = &pushBad{start: now}
		g.bad[ip] = b
	}
	b.n++
}

// pushFind: the heartbeat with this secret and its device. Caller holds s.st.mu.
func (s *Server) pushFind(secret string) (*checkDev, *Service) {
	if len(secret) != 2*pushSecretBytes {
		return nil, nil
	}
	var fd *checkDev
	var fs *Service
	for _, d := range s.checkDevs() {
		for _, sv := range d.Services {
			if sv.isPush() && subtle.ConstantTimeCompare([]byte(sv.Secret), []byte(secret)) == 1 {
				fd, fs = d, sv
			}
		}
	}
	return fd, fs
}

// handlePush: GET or POST /api/push/{secret} (a heartbeat) and
// /api/push/{secret}/fail (down at once). 200 when it counted (or the
// heartbeat is paused or its device in maintenance), else 403.
func (s *Server) handlePush(fail bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		from := clientIP(r)
		if s.pushGuard.blocked(from, now.Unix()) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		s.st.mu.Lock()
		d, sv := s.pushFind(r.PathValue("secret"))
		switch {
		case sv == nil:
			s.st.mu.Unlock()
			s.pushGuard.note(from, now.Unix())
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		case !d.pushFrom(sv, net.ParseIP(from)):
			sv.Refused, sv.RefusedAt = clip(from, 64), now.Unix()
			s.st.mu.Unlock()
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		case sv.Paused || d.Maint != nil:
		case fail:
			s.pushDown(sv, pushFailText, now)
			sv.PushBase = now.Unix()
		default:
			s.pushBeat(sv, now)
		}
		s.st.mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("OK\n"))
	}
}

// pushBase: the start of the heartbeat addresses: the agent URL of
// Settings → General ("" = not set: the website uses its own address).
// Caller holds s.st.mu.
func (s *Server) pushBase() string {
	return strings.TrimRight(s.st.st.Settings.MasterURL, "/")
}

// handlePushAddrs: GET /api/ui/locals/{id}/services/{sid}/push (admins):
// the heartbeat's secret part of its addresses.
func (s *Server) handlePushAddrs(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	d := s.checkDevOr404(w, r, false)
	if d == nil {
		return
	}
	sv := d.service(r.PathValue("sid"))
	if sv == nil || !sv.isPush() {
		http.Error(w, "heartbeat not found", http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]string{"base": s.pushBase(), "path": "/api/push/" + sv.Secret})
}

// handlePushSecret: POST /api/ui/locals/{id}/services/{sid}/secret (admins):
// a new secret; the old addresses stop working at once.
func (s *Server) handlePushSecret(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	d := s.checkDevOr404(w, r, false)
	if d == nil {
		return
	}
	sv := d.service(r.PathValue("sid"))
	if sv == nil || !sv.isPush() {
		http.Error(w, "heartbeat not found", http.StatusNotFound)
		return
	}
	sv.Secret = randHex(pushSecretBytes)
	s.st.markDirty()
	s.writeDevAudit(r, "device.heartbeat_address", d.ID, d.Name, sv.Name+": new address, the old one no longer works")
	writeJSON(w, map[string]string{"base": s.pushBase(), "path": "/api/push/" + sv.Secret})
}
