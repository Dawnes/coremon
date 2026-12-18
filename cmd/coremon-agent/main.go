// Command coremon-agent is the agent: it connects out to the master and runs what the master asks.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"coremon/internal/agent"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch cmd := os.Args[1]; cmd {
		case "version":
			fmt.Println(version)
			return
		case "console-exec":
			agent.ConsoleExec(os.Args[2:])
		case "report-lock":
			os.Exit(agent.ReportLock(os.Args[2:], os.Stdout, os.Stderr))
		case "console":
			os.Exit(agent.ConsoleSwitch(os.Args[2:], os.Stdout, os.Stderr))
		case "reboot":
			os.Exit(agent.RebootSwitch(os.Args[2:], os.Stdout, os.Stderr))
		case "status", "restart", "reload", "stop":
			os.Exit(agent.Command(cmd, os.Args[2:], version, os.Stdout, os.Stderr))
		case "-h", "/h", "-help", "--help", "help", "/?":
			agent.Usage(os.Stdout)
			return
		default:
			if !strings.HasPrefix(cmd, "-") {
				fmt.Fprintf(os.Stderr, "coremon-agent: unknown command %q\n\n", cmd)
				agent.Usage(os.Stderr)
				os.Exit(2)
			}
		}
	}
	fs := flag.NewFlagSet("coremon-agent", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cfg := fs.String("config", "/etc/coremon/agent.json", "config file")
	state := fs.String("state", "/var/lib/coremon", "state directory")
	if err := fs.Parse(os.Args[1:]); err != nil || fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "coremon-agent: unknown option in %q\n\n", strings.Join(os.Args[1:], " "))
		agent.Usage(os.Stderr)
		os.Exit(2)
	}
	log.SetFlags(0)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	code, err := agent.Run(ctx, agent.Options{ConfigPath: *cfg, StateDir: *state, Version: version, RunLock: true})
	if err != nil {
		var running *agent.AlreadyRunning
		if errors.As(err, &running) {
			fmt.Fprintln(os.Stderr, err)
		} else {
			log.Printf("fatal: %v", err)
		}
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}
