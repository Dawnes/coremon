package master

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"coremon/internal/release"
)

// waitUpd polls the status until the update stops at an end state.
func waitUpd(t *testing.T, c *uiClient) masterUpd {
	t.Helper()
	for i := 0; i < 200; i++ {
		_, body := c.do("GET", "/api/ui/master/update", "")
		var j masterUpd
		json.Unmarshal([]byte(body), &j)
		if j.End != "" {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("update did not finish")
	return masterUpd{}
}

func TestMasterUpdateSteps(t *testing.T) {
	pub, priv := keys(t)
	gh := newFakeGitHub(t)
	s := testServer(t, pub, gh.srv.URL+"/versions.json", "0.3.0")
	plat := runtime.GOOS + "-" + runtime.GOARCH
	bin := []byte(strings.Repeat("new master ", 1000))
	var idx release.Index
	idx.Add("master", release.Release{Version: "0.4.0", Assets: map[string]release.Asset{plat: gh.asset(priv, "master", "0.4.0", plat, bin)}})
	gh.publish(t, priv, idx)
	if err := s.syncIndex(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)

	// Nothing is downloaded before the user starts.
	if _, body := c.do("GET", "/api/ui/releases", ""); !strings.Contains(body, `"latest":"0.4.0"`) || s.repo.find("master", "0.4.0", runtime.GOOS, runtime.GOARCH) != nil {
		t.Fatalf("before start: %s", body)
	}
	if code, body := c.do("POST", "/api/ui/master/update", `{}`); code != 200 {
		t.Fatalf("start: %d %s", code, body)
	}
	j := waitUpd(t, c)
	if j.End != "installing" || j.Steps[0].State != "done" || j.Steps[1].State != "done" || j.Steps[2].State != "running" || j.Got != int64(len(bin)) {
		t.Fatalf("steps: %+v", j)
	}
	if !strings.Contains(j.Steps[1].Detail, "signature valid") {
		t.Errorf("verify detail %q", j.Steps[1].Detail)
	}
	if b, _ := os.ReadFile(updateRequestPath(s.cfg.DataDir)); strings.TrimSpace(string(b)) != "0.4.0" {
		t.Fatalf("install request %q", b)
	}
	if got, _ := os.ReadFile(s.repo.path("master", "0.4.0", plat)); string(got) != string(bin) {
		t.Fatal("binary not stored for the installer")
	}
	// Installing: a second start and a cancel are refused.
	if code, _ := c.do("POST", "/api/ui/master/update", `{}`); code != 409 {
		t.Error("second start accepted while installing")
	}
	if code, _ := c.do("POST", "/api/ui/master/update/cancel", `{}`); code != 409 {
		t.Error("cancel accepted while installing")
	}
	acts := []string{}
	for _, e := range s.audit.list("", "", 2) {
		acts = append(acts, e.Action)
	}
	if strings.Join(acts, ",") != "master.update,master.update_started" {
		t.Errorf("audit %v", acts)
	}
}

// Test builds: put in place by hand, kept by the index sync, offered when
// newer than the index, installed without a download, signature checked.
func TestMasterUpdateTestBuild(t *testing.T) {
	defer func(p time.Duration) { installPause = p }(installPause)
	installPause = 0
	pub, priv := keys(t)
	gh := newFakeGitHub(t)
	s := testServer(t, pub, gh.srv.URL+"/versions.json", "0.3.0")
	plat := runtime.GOOS + "-" + runtime.GOARCH
	var idx release.Index
	idx.Add("master", release.Release{Version: "0.4.0", Assets: map[string]release.Asset{plat: gh.asset(priv, "master", "0.4.0", plat, []byte("github master"))}})
	idx.Add("agent", release.Release{Version: "0.3.5", Assets: map[string]release.Asset{"linux-amd64": gh.asset(priv, "core", "0.3.5", "linux-amd64", []byte("github agent"))}})
	gh.publish(t, priv, idx)
	put := func(kind, version, p string, body []byte, sig string) {
		dir := filepath.Join(s.cfg.DataDir, "testbuilds", kind, version, p)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, binName(kind)), body, 0o755)
		os.WriteFile(filepath.Join(dir, binName(kind)+".sig"), []byte(sig+"\n"), 0o644)
	}
	bin := []byte("test master build")
	put("master", "0.4.1", plat, bin, gh.asset(priv, "master", "0.4.1", plat, bin).Signature)
	put("core", "0.3.6", "linux-amd64", []byte("test agent"), gh.asset(priv, "core", "0.3.6", "linux-amd64", []byte("test agent")).Signature)
	put("core", "0.3.7", "linux-amd64", []byte("forged"), gh.asset(priv, "core", "0.3.7", "linux-amd64", []byte("other")).Signature)
	if err := s.syncIndex(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)

	_, body := c.do("GET", "/api/ui/releases", "")
	var v struct {
		Master struct {
			Latest string `json:"latest"`
			Test   bool   `json:"test"`
		} `json:"master"`
		Repo repoSummary `json:"repo"`
	}
	json.Unmarshal([]byte(body), &v)
	if v.Master.Latest != "0.4.1" || !v.Master.Test {
		t.Fatalf("offer: %s", body)
	}
	// The agent test build is kept by the sync and marked; the forged one is refused.
	if len(v.Repo.Core) != 2 || v.Repo.Core[0].Version != "0.3.6" || !v.Repo.Core[0].Test || v.Repo.Core[1].Test || !strings.Contains(body, "core test build 0.3.7") {
		t.Fatalf("agents: %s", body)
	}
	if e := s.repo.find("core", "0.3.6", "linux", "amd64"); e == nil || e.URL == "" {
		t.Fatal("agent test build not offered for download")
	}
	if code, body := c.do("POST", "/api/ui/master/update", `{}`); code != 200 {
		t.Fatalf("start: %d %s", code, body)
	}
	j := waitUpd(t, c)
	if j.End != "installing" || !strings.Contains(j.Steps[0].Detail, "test builds") || !strings.Contains(j.Steps[1].Detail, "signature valid") {
		t.Fatalf("steps: %+v", j)
	}
	if b, _ := os.ReadFile(updateRequestPath(s.cfg.DataDir)); strings.TrimSpace(string(b)) != "0.4.1" {
		t.Fatalf("install request %q", b)
	}
	if got, _ := os.ReadFile(s.repo.path("master", "0.4.1", plat)); string(got) != string(bin) {
		t.Fatal("test build not stored for the installer")
	}
	// A newer index release wins over an older test build.
	s.mupd.job = nil
	idx.Add("master", release.Release{Version: "0.5.0", Assets: map[string]release.Asset{plat: gh.asset(priv, "master", "0.5.0", plat, []byte("newer"))}})
	gh.publish(t, priv, idx)
	s.syncIndex()
	if o := s.currentOffer(); o == nil || o.Version != "0.5.0" || o.Path != "" {
		t.Errorf("offer after a newer release: %+v", o)
	}
}

func TestMasterUpdateBadSignature(t *testing.T) {
	pub, priv := keys(t)
	_, other := keys(t)
	gh := newFakeGitHub(t)
	s := testServer(t, pub, gh.srv.URL+"/versions.json", "0.3.0")
	plat := runtime.GOOS + "-" + runtime.GOARCH
	var idx release.Index
	// Signed index, but the binary signed with another key.
	idx.Add("master", release.Release{Version: "0.4.0", Assets: map[string]release.Asset{plat: gh.asset(other, "master", "0.4.0", plat, []byte("evil"))}})
	gh.publish(t, priv, idx)
	s.syncIndex()
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/master/update", `{}`)
	j := waitUpd(t, c)
	if j.End != "failed" || j.Steps[0].State != "done" || j.Steps[1].State != "failed" || j.Steps[2].State != "waiting" || !strings.Contains(j.Steps[1].Detail, "signature") {
		t.Fatalf("steps: %+v", j)
	}
	if _, err := os.Stat(updateRequestPath(s.cfg.DataDir)); err == nil {
		t.Fatal("install requested after a failed verify")
	}
	if s.repo.find("master", "0.4.0", runtime.GOOS, runtime.GOARCH) != nil {
		t.Fatal("unverified binary stored")
	}
	// After a failure it can be started again.
	if code, _ := c.do("POST", "/api/ui/master/update", `{}`); code != 200 {
		t.Fatal("restart after failure refused")
	}
	// Let the second run end before the data folder is removed.
	if j := waitUpd(t, c); j.End != "failed" {
		t.Fatalf("second run: %+v", j)
	}
}

func TestMasterUpdateCancel(t *testing.T) {
	pub, priv := keys(t)
	gh := newFakeGitHub(t)
	s := testServer(t, pub, gh.srv.URL+"/versions.json", "0.3.0")
	plat := runtime.GOOS + "-" + runtime.GOARCH
	// A download that never ends.
	release := make(chan struct{})
	defer close(release)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer slow.Close()
	s.idx.offer = &masterOffer{Version: "0.4.0", Plat: plat, Asset: gh.asset(priv, "master", "0.4.0", plat, []byte("x"))}
	s.idx.offer.Asset.URL = slow.URL + "/master"
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/master/update", `{}`)
	time.Sleep(100 * time.Millisecond)
	if _, body := c.do("GET", "/api/ui/master/update", ""); !strings.Contains(body, `"total":1000000`) || !strings.Contains(body, `"got":7`) {
		t.Errorf("progress: %s", body)
	}
	if code, body := c.do("POST", "/api/ui/master/update/cancel", `{}`); code != 200 || !strings.Contains(body, `"end":"cancelled"`) {
		t.Fatalf("cancel: %d %s", code, body)
	}
	time.Sleep(100 * time.Millisecond)
	if _, body := c.do("GET", "/api/ui/master/update", ""); !strings.Contains(body, `"end":"cancelled"`) {
		t.Fatalf("after cancel: %s", body)
	}
	if _, err := os.Stat(updateRequestPath(s.cfg.DataDir)); err == nil {
		t.Fatal("install requested after cancel")
	}
	if e := s.audit.list("", "", 1); e[0].Action != "master.update_cancelled" {
		t.Errorf("audit %+v", e[0])
	}
}
