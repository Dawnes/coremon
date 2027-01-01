package master

// Waits per account: after 5 failed sign-ins a user name must wait 1 minute,
// then 2, 4, … up to an hour (2 minutes from a trusted network) before the
// next try is even checked. Unknown names count the same, so the answers
// never show which accounts exist. Kept in memory only; a successful sign-in,
// 24 hours without failures, a restart or "coremon-reset -unblock" clears it.

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	acctFreeTries  = 5
	acctFirstWait  = time.Minute
	acctMaxWait    = time.Hour
	acctTrustedMax = 2 * time.Minute
	acctForget     = 24 * time.Hour
	acctMaxNames   = 10000
	unblockDirName = "unblock"
	unblockEvery   = 2 * time.Second
	tooManyText    = "Too many attempts. Try again later."
)

// wrongPwKey counts wrong current passwords in My Account. User names are
// lower case, so a sign-in can never count on this key.
func wrongPwKey(name string) string { return "My Account " + name }

type acctWait struct {
	n    int   // failed sign-ins
	last int64 // the last one
}

func acctWaitFor(n int, trusted bool) time.Duration {
	if n < acctFreeTries {
		return 0
	}
	w := acctMaxWait
	if k := n - acctFreeTries; k < 7 {
		w = min(acctFirstWait<<k, acctMaxWait)
	}
	if trusted {
		w = min(w, acctTrustedMax)
	}
	return w
}

// reserveAccount counts a try before the password is checked, so tries sent
// at once cannot slip past; it reports false while the name must wait. The
// returned state undoes the count with forgiveAccount.
func (s *sessions) reserveAccount(name string, trusted bool, now time.Time) (bool, acctWait) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := now.Unix()
	e := s.acct[name]
	if e != nil && t-e.last >= int64(acctForget/time.Second) {
		delete(s.acct, name)
		e = nil
	}
	if e == nil {
		if len(s.acct) >= acctMaxNames {
			s.sweepAccounts(t)
			s.dropOldestAccount()
		}
		e = &acctWait{}
		s.acct[name] = e
	}
	prev := *e
	if t < e.last+int64(acctWaitFor(e.n, trusted)/time.Second) {
		return false, prev
	}
	e.n++
	e.last = t
	return true, prev
}

func (s *sessions) forgiveAccount(name string, prev acctWait) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev.n == 0 {
		delete(s.acct, name)
		return
	}
	if e := s.acct[name]; e != nil {
		*e = prev
	}
}

func (s *sessions) clearAccount(name string) {
	s.mu.Lock()
	delete(s.acct, name)
	s.mu.Unlock()
}

// sweepAccounts drops names without a failure for 24 hours; s.mu is held.
func (s *sessions) sweepAccounts(t int64) {
	for k, e := range s.acct {
		if t-e.last >= int64(acctForget/time.Second) {
			delete(s.acct, k)
		}
	}
}

func (s *sessions) dropOldestAccount() {
	old, at := "", int64(-1)
	for k, e := range s.acct {
		if at < 0 || e.last < at {
			old, at = k, e.last
		}
	}
	if old != "" {
		delete(s.acct, old)
	}
}

// ---- coremon-reset -unblock ----

// RequestUnblock leaves a request in the data folder; the running master
// clears that user name's wait within a few seconds.
func RequestUnblock(dataDir, name string) error {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return os.ErrInvalid
	}
	dir := filepath.Join(dataDir, unblockDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, randHex(8)), []byte(name))
}

func (s *Server) unblockLoop(stop <-chan struct{}) {
	t := time.NewTicker(unblockEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.takeUnblocks()
		}
	}
}

func (s *Server) takeUnblocks() {
	dir := filepath.Join(s.cfg.DataDir, unblockDirName)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		if !e.Type().IsRegular() || strings.HasSuffix(e.Name(), ".tmp") {
			continue
		}
		b, err := os.ReadFile(p)
		os.Remove(p)
		name := strings.ToLower(strings.TrimSpace(string(b)))
		if err != nil || name == "" || len(name) > 32 {
			continue
		}
		s.sess.clearAccount(name)
		s.sess.clearAccount(wrongPwKey(name))
		s.audit.write("root", "", "login.unblocked", name, "sign-in wait cleared with coremon-reset")
		log.Printf("sign-in wait of %s cleared", name)
	}
}
