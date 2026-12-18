package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"coremon/internal/feature"
	"coremon/internal/proto"
)

type rebootSpy struct{ called []string }

func (s *rebootSpy) Info() proto.FeatureInfo {
	return proto.FeatureInfo{Name: "system", Actions: []proto.ActionSpec{{Name: "reboot", Mutating: true}}}
}
func (s *rebootSpy) Call(c *feature.Ctx, action string) (any, error) {
	s.called = append(s.called, action)
	return map[string]any{}, nil
}

func TestRebootSwitch(t *testing.T) {
	restarts := 0
	switchRestart = func() ([]byte, error) { restarts++; return nil, nil }
	cfgPath := filepath.Join(t.TempDir(), "agent.json")
	os.WriteFile(cfgPath, []byte(`{"master_url":"https://m:8443","master_keys":["",""],"console_disabled":true}`), 0o600)
	var out, errb bytes.Buffer
	if RebootSwitch([]string{"status", "-config", cfgPath}, &out, &errb) != 0 || !strings.Contains(out.String(), "allowed") {
		t.Fatalf("default: %q %q", out.String(), errb.String())
	}
	if RebootSwitch([]string{"off", "-config", cfgPath}, &out, &errb) != 0 || restarts != 1 {
		t.Fatalf("off: %q", errb.String())
	}
	var c Config
	if loadJSON(cfgPath, &c); !c.RebootDisabled || !c.ConsoleDisabled {
		t.Fatalf("off: %+v", c)
	}
	if err := saveConfig(cfgPath, Config{MasterURL: "https://m:8443"}); err != nil {
		t.Fatal(err)
	}
	if loadJSON(cfgPath, &c); !c.RebootDisabled {
		t.Fatal("config write dropped reboot_disabled")
	}

	var mu sync.Mutex
	results := []proto.Result{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/agent/result" {
			b, _ := io.ReadAll(r.Body)
			var res proto.Result
			json.Unmarshal(b, &res)
			mu.Lock()
			results = append(results, res)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	spy := &rebootSpy{}
	cl := &client{base: srv.URL, hc: srv.Client(), plain: true}
	a := &Agent{cfg: c, opt: Options{StateDir: t.TempDir()}, cl: cl, out: newOutputBuffer(cl), running: map[string]bool{},
		feats: map[string]feature.Feature{"system": spy}, locks: map[string]*sync.Mutex{"system": {}}}
	a.execute(context.Background(), proto.Command{ID: "r1", Type: proto.CmdAction, Feature: "system", Action: "reboot"})
	mu.Lock()
	last := results[len(results)-1]
	mu.Unlock()
	if len(spy.called) != 0 || last.OK || last.Error != "reboot is disabled on this device" {
		t.Fatalf("reboot ran or was not refused: %v %+v", spy.called, last)
	}

	RebootSwitch([]string{"on", "-config", cfgPath}, &out, &errb)
	if loadJSON(cfgPath, &c); c.RebootDisabled {
		t.Fatal("on did not enable it")
	}
	a.cfg = c
	a.execute(context.Background(), proto.Command{ID: "r2", Type: proto.CmdAction, Feature: "system", Action: "reboot"})
	if len(spy.called) != 1 {
		t.Fatal("reboot did not run once allowed")
	}
}
