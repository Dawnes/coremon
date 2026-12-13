package feature

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const unitRunDir = "/run/coremon-pkg"

func unitsAvailable() bool {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	_, err := exec.LookPath("systemd-run")
	return err == nil
}

func (c *Ctx) RunUnit(env []string, name string, args ...string) (string, error) {
	// Package changes run as a temporary systemd service of their own: when
	// the agent is restarted meanwhile (needrestart, an admin), the package
	// manager finishes instead of being killed with the agent's service.
	bin, err := exec.LookPath(name)
	if err != nil || !unitsAvailable() {
		return c.Run(env, name, args...)
	}
	c.Log("$ %s %s", name, strings.Join(args, " "))
	var rb [6]byte
	rand.Read(rb[:])
	unit := "coremon-pkg-" + hex.EncodeToString(rb[:])
	if err := os.MkdirAll(unitRunDir, 0o700); err != nil {
		return "", err
	}
	file := filepath.Join(unitRunDir, unit+".out")
	defer os.Remove(file)
	sr := []string{"--quiet", "--wait", "--collect", "--service-type=exec", "--unit=" + unit,
		"-p", "StandardOutput=truncate:" + file, "-p", "StandardError=inherit"}
	for _, e := range append([]string{sysPath}, env...) {
		sr = append(sr, "--setenv="+e)
	}
	cmd := exec.Command("systemd-run", append(append(sr, "--", bin), args...)...)
	var msg bytes.Buffer
	cmd.Stdout, cmd.Stderr = &msg, &msg
	if err := cmd.Start(); err != nil {
		return "", err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var buf, part strings.Builder
	var f *os.File
	chunk := make([]byte, 32<<10)
	read := func() {
		if f == nil {
			if f, _ = os.Open(file); f == nil {
				return
			}
		}
		for {
			n, _ := f.Read(chunk)
			if n == 0 {
				return
			}
			part.Write(chunk[:n])
			s := part.String()
			i := strings.LastIndexByte(s, '\n')
			if i < 0 {
				continue
			}
			for _, l := range strings.Split(s[:i], "\n") {
				l = CollapseCR(l)
				buf.WriteString(l + "\n")
				c.Log("%s", l)
			}
			part.Reset()
			part.WriteString(s[i+1:])
		}
	}
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case err = <-done:
		case <-c.Done():
			exec.Command("systemctl", "stop", unit).Run()
			err = <-done
			if err == nil {
				err = c.Err()
			}
		case <-t.C:
			read()
			continue
		}
		break
	}
	read()
	if f != nil {
		f.Close()
	}
	if l := CollapseCR(part.String()); l != "" {
		buf.WriteString(l + "\n")
		c.Log("%s", l)
	}
	if s := strings.TrimSpace(msg.String()); s != "" {
		c.Log("%s", s)
		if err != nil {
			err = fmt.Errorf("%w: %s", err, s)
		}
	}
	return buf.String(), err
}
