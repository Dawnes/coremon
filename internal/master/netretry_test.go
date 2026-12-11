package master

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

func TestNetScanRetryAndARP(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	var mu sync.Mutex
	tries := map[string][]time.Duration{}
	s.pinger = func(_ context.Context, ip net.IP, timeout time.Duration) (time.Duration, error) {
		mu.Lock()
		defer mu.Unlock()
		k := ip.String()
		tries[k] = append(tries[k], timeout)
		if k == "10.77.0.2" || k == "10.77.0.3" && len(tries[k]) == 2 {
			return time.Millisecond, nil
		}
		return 0, errors.New("timeout")
	}
	oldRev, oldLocal, oldNeigh := reverseName, localName, neighReachable
	defer func() { neighbours, reverseName, localName, neighReachable = readARP, oldRev, oldLocal, oldNeigh }()
	neighbours = func() map[string]string { return map[string]string{} }
	reverseName = func(context.Context, string) string { return "" }
	localName = func(context.Context, string) string { return "" }
	neighReachable = func(ip string) bool { return ip == "10.77.0.4" }
	s.ipMu.Lock()
	s.ipCache, s.ipAt = map[string]bool{"10.77.0.1": true}, time.Now()
	s.ipMu.Unlock()

	cfg := NetScanSettings{On: true, IntervalMin: 60, KeepMin: 480, ForgetDays: 14,
		Subnets: []NetSubnet{{CIDR: "10.77.0.0/29", On: true}}}
	s.netScanRound(cfg, time.Now())
	s.net.mu.Lock()
	if s.net.f.Hosts["10.77.0.4"] != nil || s.net.f.Hosts["10.77.0.3"] == nil {
		t.Error("ARP counted while switched off, or the second ping was not done")
	}
	s.net.mu.Unlock()
	cfg.UseARP = true
	tries = map[string][]time.Duration{}
	s.netScanRound(cfg, time.Now())

	if d := tries["10.77.0.2"]; len(d) != 1 || d[0] != time.Second {
		t.Errorf("answered at once: %v", d)
	}
	if d := tries["10.77.0.3"]; len(d) != 2 || d[0] != time.Second || d[1] != 2*time.Second {
		t.Errorf("answered the second ping: %v", d)
	}
	if d := tries["10.77.0.6"]; len(d) != 2 {
		t.Errorf("silent address pinged %d times", len(d))
	}
	s.net.mu.Lock()
	defer s.net.mu.Unlock()
	if h := s.net.f.Hosts["10.77.0.4"]; h == nil || !h.ARP || s.net.f.Hosts["10.77.0.3"].ARP {
		t.Error("found by ARP only is not marked, or marked on a pinged one")
	}
	for ip, want := range map[string]bool{"10.77.0.2": true, "10.77.0.3": true, "10.77.0.4": true, "10.77.0.6": false} {
		if got := s.net.f.Hosts[ip] != nil; got != want {
			t.Errorf("%s listed: %v, want %v", ip, got, want)
		}
	}
}
