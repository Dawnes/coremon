package agent

// Guests: on a Proxmox VE host the agent reads its containers and VMs every
// minute and sends the list with a poll when something changed (a guest
// added, removed, renamed, started, stopped or restarted), and at least
// every 15 minutes. The master asks for it right away with CmdGuests.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"coremon/internal/feature/apps"
	"coremon/internal/proto"
)

const (
	guestEvery   = 60 * time.Second
	guestResend  = 15 * time.Minute
	guestIPCache = 15 * time.Minute
	pveTimeout   = 20 * time.Second
	ipTimeout    = 5 * time.Second
)

type guestWatch struct {
	mu      sync.Mutex
	last    *proto.GuestReport
	lastAt  time.Time
	sentSig string
	sentAt  time.Time
	pending bool
	ips     map[int]cachedIPs
	// read: the guest list of this node; nil when this is no Proxmox VE host.
	read func(ctx context.Context, w *guestWatch, force bool) *proto.GuestReport
}

type cachedIPs struct {
	ips []string
	at  time.Time
}

func newGuestWatch() *guestWatch { return &guestWatch{ips: map[int]cachedIPs{}, read: readGuests} }

func (w *guestWatch) loop(ctx context.Context) {
	w.collect(ctx, false, time.Now())
	t := time.NewTicker(guestEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			w.collect(ctx, false, now)
		}
	}
}

// collect reads the list and marks it for sending when it changed.
func (w *guestWatch) collect(ctx context.Context, force bool, now time.Time) *proto.GuestReport {
	r := w.read(ctx, w, force)
	if r == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.last != nil && restarted(w.last, r, now.Sub(w.lastAt)) {
		w.pending = true
	}
	w.last, w.lastAt = r, now
	if guestSig(r) != w.sentSig {
		w.pending = true
	}
	return r
}

// restarted: a running guest whose uptime went back (it restarted between
// two readings), which the signature does not show.
func restarted(old, cur *proto.GuestReport, gap time.Duration) bool {
	was := map[int]int64{}
	for _, g := range old.Guests {
		if g.Status == "running" {
			was[g.ID] = g.Uptime
		}
	}
	for _, g := range cur.Guests {
		if up, ok := was[g.ID]; ok && g.Status == "running" && g.Uptime+120 < up+int64(gap.Seconds()) {
			return true
		}
	}
	return false
}

// guestSig: what makes a change worth sending at once (not uptime or memory
// in use, which change all the time).
func guestSig(r *proto.GuestReport) string {
	var b strings.Builder
	b.WriteString(r.Error)
	for _, g := range r.Guests {
		fmt.Fprintf(&b, "|%d %s %s %s %v %d %d %v %v", g.ID, g.Name, g.Type, g.Status, g.Template, g.CPUs, g.MaxMem, g.MACs, g.IPs)
	}
	return b.String()
}

// take: the list for a poll when it is due; sent marks it delivered.
func (w *guestWatch) take(now time.Time) *proto.GuestReport {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.last == nil || (!w.pending && now.Sub(w.sentAt) < guestResend) {
		return nil
	}
	return aged(w.last, now.Sub(w.lastAt))
}

func (w *guestWatch) sent(r *proto.GuestReport, now time.Time) {
	if r == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sentSig, w.sentAt, w.pending = guestSig(r), now, false
}

// aged: a copy with the uptimes as they are now.
func aged(r *proto.GuestReport, since time.Duration) *proto.GuestReport {
	c := *r
	c.Guests = append([]proto.Guest(nil), r.Guests...)
	for i := range c.Guests {
		if c.Guests[i].Status == "running" && c.Guests[i].Uptime > 0 {
			c.Guests[i].Uptime += int64(since.Seconds())
		}
	}
	return &c
}

// ---- reading Proxmox VE ----

// pveResource: one entry of `pvesh get /cluster/resources --type vm`.
type pveResource struct {
	VMID     int     `json:"vmid"`
	Name     string  `json:"name"`
	Type     string  `json:"type"` // qemu, lxc
	Status   string  `json:"status"`
	Node     string  `json:"node"`
	Template int     `json:"template"`
	MaxCPU   float64 `json:"maxcpu"`
	MaxMem   uint64  `json:"maxmem"`
	Mem      uint64  `json:"mem"`
	Uptime   int64   `json:"uptime"`
}

func readGuests(ctx context.Context, w *guestWatch, force bool) *proto.GuestReport {
	if p := apps.Platform(); p == nil || p.ID != "pve" {
		return fakeGuests()
	}
	node, _ := os.Hostname()
	node, _, _ = strings.Cut(node, ".")
	r := &proto.GuestReport{Node: node, Guests: []proto.Guest{}}
	out, err := pveRun(ctx, pveTimeout, "pvesh", "get", "/cluster/resources", "--type", "vm", "--output-format", "json")
	if err != nil {
		r.Error = err.Error()
		return r
	}
	var res []pveResource
	if err := json.Unmarshal(out, &res); err != nil {
		r.Error = "unexpected answer from pvesh: " + err.Error()
		return r
	}
	now := time.Now()
	for _, x := range res {
		if x.Node != node || x.VMID <= 0 {
			continue
		}
		g := proto.Guest{ID: x.VMID, Name: x.Name, Type: "vm", Status: x.Status, Template: x.Template == 1,
			CPUs: int(x.MaxCPU), MaxMem: x.MaxMem, Mem: x.Mem, Uptime: x.Uptime}
		dir := "qemu-server"
		if x.Type == "lxc" {
			g.Type, dir = "lxc", "lxc"
		}
		conf, _ := os.ReadFile(fmt.Sprintf("/etc/pve/nodes/%s/%s/%d.conf", node, dir, x.VMID))
		var agentOn bool
		g.MACs, g.IPs, agentOn = parseGuestConf(string(conf), g.Type)
		if g.Status == "running" && len(g.IPs) == 0 && (g.Type == "lxc" || agentOn) {
			g.IPs = w.liveIPs(ctx, node, g, force, now)
		}
		if g.Status == "paused" || (g.Type == "vm" && g.Status == "running" && pausedVM(ctx, g.ID)) {
			g.Status = "paused"
		}
		r.Guests = append(r.Guests, g)
	}
	sort.Slice(r.Guests, func(i, j int) bool { return r.Guests[i].ID < r.Guests[j].ID })
	return r
}

// pausedVM: cluster/resources says "running" for a paused VM too; qm status
// tells them apart. Only asked for running VMs.
func pausedVM(ctx context.Context, id int) bool {
	out, err := pveRun(ctx, ipTimeout, "qm", "status", fmt.Sprint(id), "--verbose")
	return err == nil && strings.Contains(string(out), "qmpstatus: paused")
}

var (
	macRe    = regexp.MustCompile(`(?i)\b([0-9a-f]{2}:){5}[0-9a-f]{2}\b`)
	netKeyRe = regexp.MustCompile(`^net\d+:\s*(.*)$`)
	agentRe  = regexp.MustCompile(`^agent:\s*(1|enabled=1)\b`)
)

// parseGuestConf: the MAC addresses of a guest and, for a container, its
// static addresses; for a VM whether the QEMU guest agent is enabled.
// Snapshot sections ([name]) are skipped.
func parseGuestConf(conf, typ string) (macs, ips []string, agentOn bool) {
	for _, line := range strings.Split(conf, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			break
		}
		if agentRe.MatchString(line) {
			agentOn = true
		}
		m := netKeyRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if mac := macRe.FindString(m[1]); mac != "" {
			macs = append(macs, strings.ToLower(mac))
		}
		if typ != "lxc" {
			continue
		}
		for _, kv := range strings.Split(m[1], ",") {
			k, v, _ := strings.Cut(kv, "=")
			if k == "ip" || k == "ip6" {
				if ip, _, err := net.ParseCIDR(v); err == nil {
					ips = append(ips, ip.String())
				}
			}
		}
	}
	return
}

// liveIPs: the addresses of a running guest as Proxmox sees them now (a
// container's interfaces, or the QEMU guest agent of a VM), kept 15 minutes.
func (w *guestWatch) liveIPs(ctx context.Context, node string, g proto.Guest, force bool, now time.Time) []string {
	w.mu.Lock()
	c, ok := w.ips[g.ID]
	w.mu.Unlock()
	if ok && !force && now.Sub(c.at) < guestIPCache {
		return c.ips
	}
	var ips []string
	if g.Type == "lxc" {
		out, err := pveRun(ctx, ipTimeout, "pvesh", "get", fmt.Sprintf("/nodes/%s/lxc/%d/interfaces", node, g.ID), "--output-format", "json")
		if err == nil {
			ips = lxcIPs(out, g.MACs)
		}
	} else {
		out, err := pveRun(ctx, ipTimeout, "qm", "guest", "cmd", fmt.Sprint(g.ID), "network-get-interfaces")
		if err == nil {
			ips = agentIPs(out, g.MACs)
		}
	}
	w.mu.Lock()
	w.ips[g.ID] = cachedIPs{ips: ips, at: now}
	w.mu.Unlock()
	return ips
}

func usableIP(s string) string {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return ""
	}
	return ip.String()
}

// ownCard: whether an interface seen inside a guest is one of its own
// network cards from the Proxmox config. Interfaces made inside the guest
// (Docker and other bridges) have other MAC addresses and are left out.
// Without known MACs every interface counts.
func ownCard(hw string, macs []string) bool {
	if len(macs) == 0 {
		return true
	}
	hw = strings.ToLower(strings.TrimSpace(hw))
	for _, m := range macs {
		if m == hw {
			return true
		}
	}
	return false
}

// lxcIPs: from `pvesh get /nodes/N/lxc/ID/interfaces`, only on the
// container's own network cards (macs).
func lxcIPs(out []byte, macs []string) []string {
	var ifs []struct {
		Name   string `json:"name"`
		HWAddr string `json:"hwaddr"`
		Inet   string `json:"inet"`
		Inet6  string `json:"inet6"`
	}
	if json.Unmarshal(out, &ifs) != nil {
		return nil
	}
	var ips []string
	for _, i := range ifs {
		if !ownCard(i.HWAddr, macs) {
			continue
		}
		for _, a := range []string{i.Inet, i.Inet6} {
			ip, _, _ := strings.Cut(a, "/")
			if u := usableIP(ip); u != "" && i.Name != "lo" {
				ips = append(ips, u)
			}
		}
	}
	return ips
}

// agentIPs: from `qm guest cmd ID network-get-interfaces`, only on the
// VM's own network cards (macs).
func agentIPs(out []byte, macs []string) []string {
	var ifs []struct {
		Name   string `json:"name"`
		HWAddr string `json:"hardware-address"`
		Addrs  []struct {
			IP string `json:"ip-address"`
		} `json:"ip-addresses"`
	}
	if json.Unmarshal(out, &ifs) != nil {
		return nil
	}
	var ips []string
	for _, i := range ifs {
		if i.Name == "lo" || !ownCard(i.HWAddr, macs) {
			continue
		}
		for _, a := range i.Addrs {
			if u := usableIP(a.IP); u != "" {
				ips = append(ips, u)
			}
		}
	}
	return ips
}

func pveRun(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		msg := err.Error()
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			msg = strings.TrimSpace(string(ee.Stderr))
		}
		if ctx.Err() == context.DeadlineExceeded {
			msg = "no answer within " + timeout.String()
		}
		return nil, fmt.Errorf("%s: %s", name, clipText(msg, 300))
	}
	return out, nil
}

func clipText(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// fakeGuests: a made-up node for development (COREMON_FAKE with
// COREMON_FAKE_PVE set); nil otherwise.
func fakeGuests() *proto.GuestReport {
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
