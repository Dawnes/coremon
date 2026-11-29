package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestParseGuestConf(t *testing.T) {
	vm := `boot: order=scsi0
agent: 1
cores: 2
net0: virtio=BC:24:11:AA:BB:01,bridge=vmbr0,firewall=1
net1: e1000=bc:24:11:aa:bb:02,bridge=vmbr1
[snap1]
net0: virtio=BC:24:11:FF:FF:FF,bridge=vmbr0
`
	macs, ips, agent := parseGuestConf(vm, "vm")
	if strings.Join(macs, ",") != "bc:24:11:aa:bb:01,bc:24:11:aa:bb:02" || len(ips) != 0 || !agent {
		t.Errorf("vm: %v %v %v", macs, ips, agent)
	}
	ct := `arch: amd64
hostname: web
net0: name=eth0,bridge=vmbr0,gw=192.168.5.1,hwaddr=BC:24:11:5E:0A:17,ip=192.168.5.41/24,ip6=dhcp,type=veth
net1: name=eth1,bridge=vmbr1,hwaddr=BC:24:11:5E:0A:18,ip=dhcp,type=veth
`
	macs, ips, agent = parseGuestConf(ct, "lxc")
	if strings.Join(macs, ",") != "bc:24:11:5e:0a:17,bc:24:11:5e:0a:18" || strings.Join(ips, ",") != "192.168.5.41" || agent {
		t.Errorf("lxc: %v %v %v", macs, ips, agent)
	}
}

func TestGuestIPs(t *testing.T) {
	lxc := `[{"name":"lo","inet":"127.0.0.1/8"},{"name":"eth0","inet":"192.168.5.77/24","inet6":"fe80::1/64","hwaddr":"BC:24:11:00:00:01"},{"name":"docker0","inet":"172.17.0.1/16","hwaddr":"02:42:ac:11:00:01"}]`
	if got := strings.Join(lxcIPs([]byte(lxc), []string{"bc:24:11:00:00:01"}), ","); got != "192.168.5.77" {
		t.Errorf("lxc: %s", got)
	}
	qga := `[{"name":"lo","ip-addresses":[{"ip-address":"127.0.0.1"}]},{"name":"ens18","hardware-address":"bc:24:11:00:00:05","ip-addresses":[{"ip-address":"10.0.0.5","ip-address-type":"ipv4"},{"ip-address":"2001:db8::5","ip-address-type":"ipv6"},{"ip-address":"fe80::5","ip-address-type":"ipv6"}]},{"name":"hassio","hardware-address":"02:42:9a:00:00:01","ip-addresses":[{"ip-address":"172.30.32.1"},{"ip-address":"fd0c:ac1e:2100::1"}]}]`
	if got := strings.Join(agentIPs([]byte(qga), []string{"bc:24:11:00:00:05"}), ","); got != "10.0.0.5,2001:db8::5" {
		t.Errorf("guest agent: %s", got)
	}
	// No MACs from the config: every interface counts.
	if got := strings.Join(agentIPs([]byte(qga), nil), ","); got != "10.0.0.5,2001:db8::5,172.30.32.1,fd0c:ac1e:2100::1" {
		t.Errorf("guest agent without macs: %s", got)
	}
}

// The list goes with a poll when it changed, and otherwise every 15 minutes.
func TestGuestWatchSending(t *testing.T) {
	cur := &proto.GuestReport{Node: "pve1", Guests: []proto.Guest{{ID: 100, Name: "ct", Type: "lxc", Status: "running", Uptime: 1000}}}
	w := &guestWatch{ips: map[int]cachedIPs{}, read: func(context.Context, *guestWatch, bool) *proto.GuestReport {
		c := *cur
		c.Guests = append([]proto.Guest(nil), cur.Guests...)
		return &c
	}}
	t0 := time.Now()
	w.collect(context.Background(), false, t0)
	r := w.take(t0)
	if r == nil {
		t.Fatal("first list not sent")
	}
	w.sent(r, t0)
	// Only uptime moved: nothing to send.
	cur.Guests[0].Uptime = 1060
	w.collect(context.Background(), false, t0.Add(time.Minute))
	if w.take(t0.Add(time.Minute)) != nil {
		t.Fatal("sent without a change")
	}
	// Stopped: sent at once.
	cur.Guests[0].Status, cur.Guests[0].Uptime = "stopped", 0
	w.collect(context.Background(), false, t0.Add(2*time.Minute))
	r = w.take(t0.Add(2 * time.Minute))
	if r == nil || r.Guests[0].Status != "stopped" {
		t.Fatal("stop not sent")
	}
	w.sent(r, t0.Add(2*time.Minute))
	// A failed poll does not count as sent: still due.
	cur.Guests = append(cur.Guests, proto.Guest{ID: 101, Type: "vm", Status: "running", Uptime: 5})
	w.collect(context.Background(), false, t0.Add(3*time.Minute))
	if w.take(t0.Add(3*time.Minute)) == nil || w.take(t0.Add(3*time.Minute)) == nil {
		t.Fatal("new guest not kept due")
	}
	w.sent(w.take(t0.Add(3*time.Minute)), t0.Add(3*time.Minute))
	// A restart (uptime went back) is a change.
	cur.Guests[1].Uptime = 10
	w.collect(context.Background(), false, t0.Add(10*time.Minute))
	if w.take(t0.Add(10*time.Minute)) == nil {
		t.Fatal("restart not sent")
	}
	w.sent(w.take(t0.Add(10*time.Minute)), t0.Add(10*time.Minute))
	// Nothing changed for 15 minutes: sent again, with the uptime of now.
	w.collect(context.Background(), false, t0.Add(25*time.Minute))
	if r := w.take(t0.Add(25*time.Minute + 30*time.Second)); r == nil || r.Guests[1].Uptime != 40 {
		t.Fatalf("resend: %+v", r)
	}
	// No Proxmox: nothing at all.
	none := &guestWatch{ips: map[int]cachedIPs{}, read: func(context.Context, *guestWatch, bool) *proto.GuestReport { return nil }}
	none.collect(context.Background(), false, t0)
	if none.take(t0) != nil {
		t.Fatal("list from a non-Proxmox device")
	}
}
