package apps

import (
	"strings"
	"testing"
)

func TestNewApplications(t *testing.T) {
	var status strings.Builder
	for _, p := range []struct{ pkg, ver string }{
		{"dnsmasq", "2.90-4"}, {"dnsmasq-base", "2.90-4"}, {"caddy", "2.6.2-6"}, {"cups-daemon", "2.4.2-3"},
		{"pdns-server", "4.7.3-2"}, {"pdns-recursor", "4.8.4-1"}, {"nfs-kernel-server", "1:2.6.2-4"},
		{"libcurl4t64", "8.11.1-1"}, {"libc6", "2.40-6"}, {"containerd.io", "1.7.24-1"},
		{"qbittorrent-nox", "4.6.7-1"}, {"jellyfin-server", "10.10.3+deb12"},
	} {
		status.WriteString("Package: " + p.pkg + "\nStatus: install ok installed\nVersion: " + p.ver + "\n\n")
	}
	sys := &System{Active: map[string]bool{"cups.service": true, "cups-browsed.service": false}, Enabled: map[string]bool{"cups.service": true}}
	by := map[string]App{}
	for _, a := range scan(strings.NewReader(status.String()), sys, nil) {
		by[a.Name] = a
	}
	for name, want := range map[string]string{
		"dnsmasq": "2.90", "Caddy": "2.6.2", "CUPS": "2.4.2", "PowerDNS Authoritative": "4.7.3", "PowerDNS Recursor": "4.8.4",
		"NFS server": "2.6.2", "curl (libcurl)": "8.11.1", "glibc": "2.40", "containerd": "1.7.24", "qBittorrent": "4.6.7", "Jellyfin": "10.10.3",
	} {
		if a := by[name]; !a.Installed || a.Version != want {
			t.Errorf("%s: %+v", name, a)
		}
	}
	if a := by["CUPS"]; a.Running != "running" || a.Boot != "enabled" {
		t.Errorf("CUPS service: %+v", a)
	}
	if by["dnsmasq"].Package != "dnsmasq" || by["Plex"].Installed {
		t.Errorf("dnsmasq-base counted, or Plex shown: %+v %+v", by["dnsmasq"], by["Plex"])
	}

	// Rocky/RHEL: nfs-utils is on every NFS client too; only an enabled or
	// running NFS server counts.
	info := map[string]pkgInfo{"nfs-utils": {ver: "2.5.4-26.el9", src: "nfs-utils", srcVer: "2.5.4-26.el9"}}
	nfs := func(sys *System) bool {
		for _, a := range scanInfo(info, famEL, sys, nil) {
			if a.Name == "NFS server" {
				return a.Installed
			}
		}
		return false
	}
	if nfs(&System{Active: map[string]bool{"nfs-server.service": false}, Enabled: map[string]bool{}}) {
		t.Error("NFS client counted as an NFS server")
	}
	if !nfs(&System{Active: map[string]bool{"nfs-server.service": true}, Enabled: map[string]bool{"nfs-server.service": true}}) {
		t.Error("enabled NFS server not counted")
	}
}
