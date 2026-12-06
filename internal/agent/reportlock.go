package agent

// "coremon-agent report-lock on|off|status": sets report_only_locked in
// agent.json and restarts the agent so it takes effect.

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"coremon/internal/feature/apps"
)

// ReportLock runs the report-lock command and returns the exit code.
func ReportLock(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("report-lock", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "/etc/coremon/agent.json", "config file")
	usage := func() int {
		fmt.Fprintln(stderr, "usage: coremon-agent report-lock on|off|status [-config file]")
		return 2
	}
	if len(args) == 0 {
		return usage()
	}
	cmd := args[0]
	if cmd != "on" && cmd != "off" && cmd != "status" {
		return usage()
	}
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
		return usage()
	}

	// A map keeps every other setting in the file exactly as it is.
	b, err := os.ReadFile(*cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "read %s: %v\n", *cfgPath, err)
		return 1
	}
	m := map[string]any{}
	if err := json.Unmarshal(b, &m); err != nil {
		fmt.Fprintf(stderr, "%s is not valid JSON: %v\n", *cfgPath, err)
		return 1
	}
	locked, _ := m["report_only_locked"].(bool)

	if cmd == "status" {
		if locked {
			fmt.Fprintf(stdout, "report-only is locked (%s)\n", *cfgPath)
		} else {
			fmt.Fprintf(stdout, "report-only is not locked (%s)\n", *cfgPath)
		}
		return 0
	}
	want := cmd == "on"

	if locked != want {
		m["report_only_locked"] = want
		if err := saveJSON(*cfgPath, m, 0o600); err != nil {
			fmt.Fprintf(stderr, "write %s: %v\n", *cfgPath, err)
			return 1
		}
	}
	if want {
		fmt.Fprintln(stdout, "report-only locked: the master can no longer allow changes on this device")
	} else {
		fmt.Fprintln(stdout, "report-only lock removed: the device stays report only until an admin allows changes in the master")
	}

	restart := exec.Command("systemctl", "restart", "coremon-agent.service")
	if apps.OpenRC() {
		restart = exec.Command("rc-service", "coremon-agent", "restart")
	}
	if out, err := restart.CombinedOutput(); err != nil {
		fmt.Fprintf(stderr, "restarting the agent failed (%v): %s\nrestart it yourself to apply the change\n", err, out)
		return 1
	}
	fmt.Fprintln(stdout, "agent restarted")
	return 0
}
