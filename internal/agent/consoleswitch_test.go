package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConsoleSwitch(t *testing.T) {
	restarts := 0
	switchRestart = func() ([]byte, error) { restarts++; return nil, nil }
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "agent.json")
	os.WriteFile(cfgPath, []byte(`{"master_url":"https://m:8443","master_keys":["",""],"report_only_locked":true}`), 0o600)
	var out, errb bytes.Buffer
	if ConsoleSwitch([]string{"status", "-config", cfgPath}, &out, &errb) != 0 || !strings.Contains(out.String(), "enabled") {
		t.Fatalf("default: %q %q", out.String(), errb.String())
	}
	if ConsoleSwitch([]string{"off", "-config", cfgPath}, &out, &errb) != 0 || restarts != 1 {
		t.Fatalf("off: %q", errb.String())
	}
	var c Config
	if loadJSON(cfgPath, &c); !c.ConsoleDisabled || !c.ReportOnlyLocked {
		t.Fatalf("off: %+v", c)
	}
	if err := saveConfig(cfgPath, Config{MasterURL: "https://m:8443"}); err != nil {
		t.Fatal(err)
	}
	if loadJSON(cfgPath, &c); !c.ConsoleDisabled {
		t.Fatal("config write dropped console_disabled")
	}

	a := &Agent{cfg: c}
	if err := a.consoleOff(); err == nil || err.Error() != "the console is disabled on this device" {
		t.Fatalf("console line on a disabled console: %v", err)
	}

	ConsoleSwitch([]string{"on", "-config", cfgPath}, &out, &errb)
	if loadJSON(cfgPath, &c); c.ConsoleDisabled {
		t.Fatal("on did not enable it")
	}
}
