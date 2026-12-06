package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportLock(t *testing.T) {
	dir := t.TempDir()
	a := &Agent{opt: Options{StateDir: dir}, running: map[string]bool{}, locked: true}
	if err := a.setMode(true); err != nil || !a.reportOnly() {
		t.Fatal("lock must set report only")
	}
	if err := a.setMode(false); err != errReportLocked || !a.reportOnly() {
		t.Fatalf("master must not unlock: %v", err)
	}

	// The agent's own config writes keep a value changed by hand.
	cfgPath := filepath.Join(dir, "agent.json")
	os.WriteFile(cfgPath, []byte(`{"master_url":"https://m:8443","master_keys":["",""],"report_only_locked":true}`), 0o600)
	if err := saveConfig(cfgPath, Config{MasterURL: "https://m:8443"}); err != nil {
		t.Fatal(err)
	}
	var c Config
	if loadJSON(cfgPath, &c); !c.ReportOnlyLocked {
		t.Fatal("config write dropped the lock")
	}

	// The command keeps other settings and reports the state.
	var out, errb bytes.Buffer
	if ReportLock([]string{"status", "-config", cfgPath}, &out, &errb) != 0 || !strings.Contains(out.String(), "is locked") {
		t.Fatalf("status: %q %q", out.String(), errb.String())
	}
	if ReportLock([]string{"maybe"}, &out, &errb) != 2 {
		t.Fatal("bad word accepted")
	}
	b, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(b), `"master_url"`) {
		t.Fatal("settings lost")
	}
}

func TestModeIsStoredAndKept(t *testing.T) {
	dir := t.TempDir()
	a := &Agent{opt: Options{StateDir: dir}, running: map[string]bool{}}
	if a.reportOnly() {
		t.Fatal("new agent must allow changes")
	}
	if err := a.setMode(true); err != nil {
		t.Fatal(err)
	}
	// A restarted agent reads the stored mode.
	b := &Agent{opt: Options{StateDir: dir}}
	if err := loadJSON(b.modePath(), &b.mode); err != nil || !b.mode.ReportOnly {
		t.Fatalf("stored mode not restored: %+v %v", b.mode, err)
	}
	if err := a.setMode(false); err != nil || a.reportOnly() {
		t.Fatal("allow changes failed")
	}
	if !a.claim("c1") || a.claim("c1") {
		t.Fatal("a command must be claimed only once")
	}
}
