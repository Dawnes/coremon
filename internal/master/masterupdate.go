package master

// The master update from the website, in three steps the user watches:
// download (from GitHub, only once the user starts it), verify (the release
// signature over the file's SHA-256) and install (handed to the root
// service, which checks the signature again, installs and restarts).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"coremon/internal/release"
	"coremon/internal/sign"
)

// masterOffer: the newest master in the version index for this platform,
// when it is newer than the running one.
type masterOffer struct {
	Version string
	Plat    string
	Asset   release.Asset
	Path    string // a test build: the file on this system (nothing to download)
}

// currentOffer: the newer master for this system, from the version index or
// a test build, whichever is newer; nil when there is none.
func (s *Server) currentOffer() *masterOffer {
	s.idx.mu.Lock()
	o := s.idx.offer
	s.idx.mu.Unlock()
	plat := runtime.GOOS + "-" + runtime.GOARCH
	if e := s.repo.testMaster(plat); e != nil && versionLess(s.cfg.Version, e.Version) && (o == nil || versionLess(o.Version, e.Version)) {
		return &masterOffer{Version: e.Version, Plat: plat, Path: e.Path,
			Asset: release.Asset{SHA256: e.SHA256, Signature: e.Signature, Size: e.Size}}
	}
	return o
}

type updStep struct {
	State  string `json:"state"` // waiting, running, done, failed, cancelled
	Detail string `json:"detail,omitempty"`
}

type masterUpd struct {
	Version string     `json:"version"`
	From    string     `json:"from"`
	Step    int        `json:"step"` // the active step: 0 download, 1 verify, 2 install
	Steps   [3]updStep `json:"steps"`
	Got     int64      `json:"got"`
	Total   int64      `json:"total"`
	// End: "" while download or verify runs; "installing" once handed to the
	// root service; "failed" or "cancelled".
	End    string `json:"end,omitempty"`
	cancel context.CancelFunc
}

// installPause: the wait before the install is handed to the root service.
var installPause = 1500 * time.Millisecond

type masterUpdState struct {
	mu  sync.Mutex
	job *masterUpd
}

func (u *masterUpdState) view() any {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.job == nil {
		return map[string]any{}
	}
	j := *u.job
	return j
}

func (u *masterUpdState) set(f func(j *masterUpd)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u.job)
}

// handleMasterUpdate: POST /api/ui/master/update starts the three steps.
func (s *Server) handleMasterUpdate(w http.ResponseWriter, r *http.Request) {
	s.repo.rescanTests()
	offer := s.currentOffer()
	if offer == nil || !versionLess(s.cfg.Version, offer.Version) {
		http.Error(w, "no newer master version for this system in the version index", http.StatusBadRequest)
		return
	}
	s.mupd.mu.Lock()
	if j := s.mupd.job; j != nil && (j.End == "" || j.End == "installing") {
		// Running, or handed to the installer (the master restarts).
		s.mupd.mu.Unlock()
		http.Error(w, "an update of the master is already running", http.StatusConflict)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &masterUpd{Version: offer.Version, From: s.cfg.Version, Total: offer.Asset.Size, cancel: cancel}
	j.Steps = [3]updStep{{State: "running"}, {State: "waiting"}, {State: "waiting"}}
	s.mupd.job = j
	s.mupd.mu.Unlock()
	s.audit.write(actor(r), clientIP(r), "master.update_started", offer.Version, "from "+s.cfg.Version)
	go s.runMasterUpdate(ctx, *offer, actor(r), clientIP(r))
	writeJSON(w, s.mupd.view())
}

func (s *Server) handleMasterUpdateStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.mupd.view())
}

// handleMasterUpdateCancel: POST /api/ui/master/update/cancel, during
// download or verify only.
func (s *Server) handleMasterUpdateCancel(w http.ResponseWriter, r *http.Request) {
	s.mupd.mu.Lock()
	j := s.mupd.job
	if j == nil || j.End != "" || j.Step == 2 {
		s.mupd.mu.Unlock()
		http.Error(w, "no update to stop (installing cannot be stopped)", http.StatusConflict)
		return
	}
	j.End = "cancelled"
	j.Steps[j.Step] = updStep{State: "cancelled", Detail: "stopped"}
	j.cancel()
	v := j.Version
	s.mupd.mu.Unlock()
	s.audit.write(actor(r), clientIP(r), "master.update_cancelled", v, "stopped before installing")
	writeJSON(w, s.mupd.view())
}

func (s *Server) runMasterUpdate(ctx context.Context, o masterOffer, who, ip string) {
	stopped := func() bool {
		s.mupd.mu.Lock()
		defer s.mupd.mu.Unlock()
		return s.mupd.job.End == "cancelled"
	}
	// Written to the audit log before the job shows "failed", so the job
	// has done everything once it shows an end.
	fail := func(step int, msg string) {
		s.audit.write(who, ip, "master.update_failed", o.Version, msg)
		log.Printf("master update to %s failed: %s", o.Version, msg)
		s.mupd.set(func(j *masterUpd) {
			if j.End == "cancelled" {
				return
			}
			j.End, j.Steps[step] = "failed", updStep{State: "failed", Detail: msg}
		})
	}

	// 1. Download (a test build is already on this system: read it).
	a := o.Asset
	var body []byte
	var err error
	host := "GitHub"
	if o.Path != "" {
		host = "the test builds on this system"
		body, err = os.ReadFile(o.Path)
		if err == nil {
			s.mupd.set(func(j *masterUpd) { j.Got, j.Total = int64(len(body)), int64(len(body)) })
		}
	} else {
		if !strings.HasPrefix(a.URL, "https://") && s.cfg.IndexURL == "" {
			fail(0, "the download address is not https")
			return
		}
		body, err = s.download(ctx, a.URL, 256<<20, func(n, total int64) {
			s.mupd.set(func(j *masterUpd) {
				j.Got = n
				if total > 0 {
					j.Total = total
				}
			})
		})
		if u, err := url.Parse(a.URL); err == nil && !strings.HasSuffix(u.Hostname(), "github.com") && !strings.HasSuffix(u.Hostname(), "githubusercontent.com") {
			host = u.Hostname()
		}
	}
	if stopped() {
		return
	}
	if err != nil {
		fail(0, err.Error())
		return
	}
	s.mupd.set(func(j *masterUpd) {
		j.Steps[0] = updStep{State: "done", Detail: fmt.Sprintf("%.1f MB from %s", float64(len(body))/1e6, host)}
		j.Step, j.Steps[1] = 1, updStep{State: "running"}
	})

	// 2. Verify: the release signature covers the SHA-256 of the file.
	goos, arch, _ := strings.Cut(o.Plat, "-")
	sum := sha256.Sum256(body)
	got := hex.EncodeToString(sum[:])
	if !sign.Verify(s.repo.pub, sign.Message("master", binName("master"), o.Version, goos, arch, a.SHA256), a.Signature) {
		fail(1, "the release signature is not valid — not installing")
		return
	}
	if got != strings.ToLower(a.SHA256) {
		fail(1, "the file does not match its signed SHA-256 — not installing")
		return
	}
	dst := s.repo.path("master", o.Version, o.Plat)
	err = os.MkdirAll(filepath.Dir(dst), 0o755)
	if err == nil {
		err = os.WriteFile(dst+".tmp", body, 0o755)
	}
	if err == nil {
		err = os.WriteFile(dst+".sig", []byte(a.Signature+"\n"), 0o644)
	}
	if err == nil {
		err = os.Rename(dst+".tmp", dst)
	}
	if err != nil {
		fail(1, "storing the file: "+err.Error())
		return
	}
	s.repo.scan()

	// 3. Install: from here on it cannot be stopped.
	s.mupd.mu.Lock()
	j := s.mupd.job
	if j.End == "cancelled" {
		s.mupd.mu.Unlock()
		return
	}
	j.Steps[1] = updStep{State: "done", Detail: "signature valid, SHA-256 " + got[:12] + "…"}
	j.Step, j.Steps[2] = 2, updStep{State: "running"}
	s.mupd.mu.Unlock()
	// Download and verify often take less than a second: give the dialog a
	// moment to show them before the master goes away for the restart.
	time.Sleep(installPause)

	p := updateRequestPath(s.cfg.DataDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		fail(2, err.Error())
		return
	}
	if err := os.WriteFile(p, []byte(o.Version+"\n"), 0o600); err != nil {
		fail(2, err.Error())
		return
	}
	s.audit.write(who, ip, "master.update", o.Version, "from "+s.cfg.Version)
	s.mupd.set(func(j *masterUpd) {
		j.End, j.Steps[2].Detail = "installing", "handed to the installer; the master restarts"
	})
	go func() {
		time.Sleep(20 * time.Second)
		if _, err := os.Stat(p); err == nil {
			log.Printf("master update request not picked up; is coremon-master-update.path enabled?")
		}
	}()
}

// download: GET with progress (bytes so far, total when known).
func (s *Server) download(ctx context.Context, u string, max int64, progress func(n, total int64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "coremon-master/"+s.cfg.Version)
	resp, err := s.idx.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download: %s", resp.Status)
	}
	total := resp.ContentLength
	if total > max {
		return nil, fmt.Errorf("download: file too large")
	}
	var buf []byte
	chunk := make([]byte, 64<<10)
	last := time.Time{}
	for {
		n, err := resp.Body.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if int64(len(buf)) > max {
			return nil, fmt.Errorf("download: file too large")
		}
		if time.Since(last) > 200*time.Millisecond || err != nil {
			progress(int64(len(buf)), total)
			last = time.Now()
		}
		if err == io.EOF {
			return buf, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
