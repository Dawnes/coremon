package agent

// "coremon-agent report-lock|console|reboot on|off|status": set
// report_only_locked, console_disabled or reboot_disabled in agent.json and
// restart the agent so it takes effect.

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"coremon/internal/feature/apps"
)

type configSwitch struct {
	name, key       string
	setOn           bool // the value of key for "on"
	isOn, isOff     string
	saidOn, saidOff string
}

var switchRestart = func() ([]byte, error) {
	if apps.OpenRC() {
		return exec.Command("rc-service", "coremon-agent", "restart").CombinedOutput()
	}
	return exec.Command("systemctl", "restart", "coremon-agent.service").CombinedOutput()
}

func ReportLock(args []string, stdout, stderr io.Writer) int {
	return runSwitch(configSwitch{name: "report-lock", key: "report_only_locked", setOn: true,
		isOn: "report-only is locked", isOff: "report-only is not locked",
		saidOn:  "report-only locked: the master can no longer allow changes on this device",
		saidOff: "report-only lock removed: the device stays report only until an admin allows changes in the master"},
		args, stdout, stderr)
}

func ConsoleSwitch(args []string, stdout, stderr io.Writer) int {
	return runSwitch(configSwitch{name: "console", key: "console_disabled", setOn: false,
		isOn: "the console is enabled", isOff: "the console is disabled",
		saidOn: "console enabled", saidOff: "console disabled: the master can no longer run commands on this device"},
		args, stdout, stderr)
}

func RebootSwitch(args []string, stdout, stderr io.Writer) int {
	return runSwitch(configSwitch{name: "reboot", key: "reboot_disabled", setOn: false,
		isOn: "reboots from the master are allowed", isOff: "reboots from the master are disabled",
		saidOn: "reboot enabled", saidOff: "reboot disabled: the master can no longer reboot this device"},
		args, stdout, stderr)
}

func runSwitch(sw configSwitch, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(sw.name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "/etc/coremon/agent.json", "config file")
	usage := func() int {
		fmt.Fprintf(stderr, "usage: coremon-agent %s on|off|status [-config file]\n", sw.name)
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
	val, _ := m[sw.key].(bool)
	on := val == sw.setOn

	if cmd == "status" {
		if on {
			fmt.Fprintf(stdout, "%s (%s)\n", sw.isOn, *cfgPath)
		} else {
			fmt.Fprintf(stdout, "%s (%s)\n", sw.isOff, *cfgPath)
		}
		return 0
	}
	want := cmd == "on"
	if on != want {
		m[sw.key] = sw.setOn == want
		if err := saveJSON(*cfgPath, m, 0o600); err != nil {
			fmt.Fprintf(stderr, "write %s: %v\n", *cfgPath, err)
			return 1
		}
	}
	if want {
		fmt.Fprintln(stdout, sw.saidOn)
	} else {
		fmt.Fprintln(stdout, sw.saidOff)
	}

	if out, err := switchRestart(); err != nil {
		fmt.Fprintf(stderr, "restarting the agent failed (%v): %s\nrestart it yourself to apply the change\n", err, out)
		return 1
	}
	fmt.Fprintln(stdout, "agent restarted")
	return 0
}
