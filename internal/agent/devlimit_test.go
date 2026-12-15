package agent

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestStopsAtDeviceLimit(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "device limit reached: this master already has 2000 agent devices", http.StatusConflict)
	}))
	defer srv.Close()
	dir := t.TempDir()
	_, ak, _ := ed25519.GenerateKey(rand.Reader)
	a := &Agent{opt: Options{ConfigPath: filepath.Join(dir, "agent.json"), StateDir: dir},
		cfg: Config{MasterURL: srv.URL, MasterKeys: [2]string{payloadKey(t), ""}, Token: "tok"}, agentKey: ak}
	a.cl = newSealedClient(srv.URL, a.cfg.MasterKeys, ak)

	err := a.ensureEnrolled(context.Background())
	if !errors.Is(err, errDeviceLimit) {
		t.Fatalf("want the device-limit stop, got %v", err)
	}
	if err := saveJSON(a.opt.ConfigPath, a.cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cliStatus(a.opt.ConfigPath, dir, "0.3.35", &out)
	if !strings.Contains(out.String(), "registration refused on") || !strings.Contains(out.String(), "2000 agent devices") {
		t.Fatalf("status does not show the reason:\n%s", out.String())
	}
}
