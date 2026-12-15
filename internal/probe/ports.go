package probe

// Detailed scan: which TCP ports of an address accept a connection. Only a
// connect and a close; nothing is sent or read. Used by the master and by an
// agent that checks agentless devices, with the port list the master gives.

import (
	"context"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"
)

const (
	MaxScanPorts   = 1024
	MaxScanTargets = 256
)

var dialPort = func(ctx context.Context, addr string, timeout time.Duration) error {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err == nil {
		c.Close()
	}
	return err
}

// OpenPorts tries every port; sem limits the connections at the same time,
// also across calls that share it. The open ports come back sorted.
func OpenPorts(ctx context.Context, ip net.IP, ports []int, timeout time.Duration, sem chan struct{}) []int {
	var mu sync.Mutex
	var wg sync.WaitGroup
	open := []int{}
	for _, p := range ports {
		if p < 1 || p > 65535 {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return open
		}
		wg.Add(1)
		go func(p int) {
			defer func() { <-sem; wg.Done() }()
			if dialPort(ctx, net.JoinHostPort(ip.String(), strconv.Itoa(p)), timeout) == nil {
				mu.Lock()
				open = append(open, p)
				mu.Unlock()
			}
		}(p)
	}
	wg.Wait()
	slices.Sort(open)
	return open
}
