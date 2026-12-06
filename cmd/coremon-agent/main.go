// Command coremon-agent is the agent: it connects out to the master and runs what the master asks.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"coremon/internal/agent"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "console-exec" {
		agent.ConsoleExec(os.Args[2:]) // does not return
	}
	if len(os.Args) > 1 && os.Args[1] == "report-lock" {
		os.Exit(agent.ReportLock(os.Args[2:], os.Stdout, os.Stderr))
	}
	cfg := flag.String("config", "/etc/coremon/agent.json", "config file")
	state := flag.String("state", "/var/lib/coremon", "state directory")
	flag.Parse()
	log.SetFlags(0)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	code, err := agent.Run(ctx, agent.Options{ConfigPath: *cfg, StateDir: *state, Version: version})
	if err != nil {
		log.Printf("fatal: %v", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}
