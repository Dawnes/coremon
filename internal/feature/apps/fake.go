//go:build fake

package apps

// Simulated applications for development builds (-tags fake, COREMON_FAKE=1).

import (
	"os"
	"strings"
)

func init() {
	fakeApps = func() []App {
		if os.Getenv("COREMON_FAKE") != "1" {
			return nil
		}
		status := fakeStatus
		if v := os.Getenv("COREMON_FAKE_PVE"); v != "" {
			status += "\nPackage: pve-manager\nStatus: install ok installed\nVersion: " + v + "\n"
		}
		return scan(strings.NewReader(status), fakeSystem(), func(p []string) map[string]string {
			m := map[string]string{}
			for _, n := range p {
				m[n] = "Debian"
				if n == "pve-manager" {
					m[n] = "Proxmox"
				}
			}
			return m
		})
	}
}
