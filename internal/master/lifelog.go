package master

// The audit log lines for each start and stop of the master. A small file
// remembers the last run: its version, whether it was stopped normally, and
// what tells one boot of the machine from the next.

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const lastRunFile = "lastrun.json"

type lastRun struct {
	Version string `json:"version"`
	Boot    string `json:"boot"`
	Stopped bool   `json:"stopped"`
}

// bootMark differs after every reboot. In a container the boot ID and the
// boot time are the host's, so the start of process 1 is part of it.
func bootMark() string {
	id, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	mark := strings.TrimSpace(string(id))
	if b, err := os.ReadFile("/proc/1/stat"); err == nil {
		// The name, in brackets, can hold spaces; the start time is field 22.
		rest := string(b[strings.LastIndexByte(string(b), ')')+1:])
		if f := strings.Fields(rest); len(f) > 19 {
			mark += ":" + f[19]
		}
	}
	return mark
}

func startText(version, boot string, last *lastRun) string {
	t := "Coremon " + version + " started"
	if last == nil {
		return t
	}
	if boot != "" && last.Boot != "" && boot != last.Boot {
		t += " after a reboot of the server"
	}
	if last.Version != "" && last.Version != version {
		t += ", updated from " + last.Version
	}
	if !last.Stopped {
		t += "; it was not stopped normally before"
	}
	return t
}

func (s *Server) saveLastRun(r lastRun) {
	b, _ := json.Marshal(r)
	if err := writeAtomic(filepath.Join(s.cfg.DataDir, lastRunFile), b); err != nil {
		log.Printf("%s: %v", lastRunFile, err)
	}
}

func (s *Server) logStart(boot string) {
	var last *lastRun
	if b, err := os.ReadFile(filepath.Join(s.cfg.DataDir, lastRunFile)); err == nil {
		var r lastRun
		if json.Unmarshal(b, &r) == nil {
			last = &r
		}
	}
	s.audit.write("master", "", "master.started", "", startText(s.cfg.Version, boot, last))
	s.saveLastRun(lastRun{Version: s.cfg.Version, Boot: boot})
	s.running.Store(true)
}

func (s *Server) logStop(boot, why string) {
	if !s.running.CompareAndSwap(true, false) {
		return
	}
	s.audit.write("master", "", "master.stopped", "", "Coremon "+s.cfg.Version+" stopped"+why)
	s.saveLastRun(lastRun{Version: s.cfg.Version, Boot: boot, Stopped: true})
}
