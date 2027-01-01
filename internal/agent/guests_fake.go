//go:build fake

package agent

// Simulated guests for development builds (-tags fake, COREMON_FAKE=1).

import (
	"os"

	"coremon/internal/proto"
)

func init() { fakeGuests = simulatedGuests }

func simulatedGuests() *proto.GuestReport {
	if os.Getenv("COREMON_FAKE") != "1" || os.Getenv("COREMON_FAKE_PVE") == "" {
		return nil
	}
	return &proto.GuestReport{Node: "pve1", Guests: []proto.Guest{
		{ID: 100, Name: "network", Type: "lxc", Status: "running", CPUs: 1, MaxMem: 512 << 20, Mem: 92 << 20, Uptime: 3*86400 + 4000, MACs: []string{"bc:24:11:5e:0a:17"}, IPs: []string{"192.168.5.41"}},
		{ID: 101, Name: "web-02", Type: "lxc", Status: "running", CPUs: 2, MaxMem: 2 << 30, Mem: 610 << 20, Uptime: 86400 + 7200, MACs: []string{"bc:24:11:00:00:02"}, IPs: []string{"192.168.5.60"}},
		{ID: 102, Name: "backup", Type: "lxc", Status: "stopped", CPUs: 1, MaxMem: 1 << 30, MACs: []string{"bc:24:11:00:00:03"}},
		{ID: 200, Name: "win11", Type: "vm", Status: "running", CPUs: 4, MaxMem: 8 << 30, Mem: 5 << 30, Uptime: 5400, MACs: []string{"bc:24:11:00:00:04"}},
		{ID: 201, Name: "lab-vm", Type: "vm", Status: "paused", CPUs: 2, MaxMem: 4 << 30, Mem: 3 << 30, Uptime: 600, MACs: []string{"bc:24:11:00:00:05"}},
		{ID: 9000, Name: "debian-template", Type: "vm", Status: "stopped", Template: true, CPUs: 2, MaxMem: 2 << 30},
	}}
}
