package probe

// One ping for Network → Reachabilitizer (CmdNetPing), from the master or an agent.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"coremon/internal/proto"
)

func NetPing(ctx context.Context, p proto.NetPingParams) (proto.NetPingResult, error) {
	var res proto.NetPingResult
	timeout := time.Duration(p.TimeoutMs) * time.Millisecond
	if timeout <= 0 || timeout > 5*time.Second {
		timeout = 2 * time.Second
	}
	var src net.IP
	if p.Source != "" {
		src = net.ParseIP(p.Source)
		if src == nil || src.IsLoopback() || !ownAddr(src) {
			return res, fmt.Errorf("%s is not one of this device's own addresses", p.Source)
		}
	}
	ip, err := resolveTarget(ctx, p.Target, src)
	if err != nil {
		return res, err
	}
	res.Addr = ip.String()
	rtt, err := PingFrom(ctx, ip, src, timeout)
	var se *SetupError
	switch {
	case errors.As(err, &se):
		return res, err
	case err != nil:
		res.Error = err.Error()
	default:
		res.Reply, res.Ms = true, float64(rtt.Microseconds())/1000
	}
	return res, nil
}

func resolveTarget(ctx context.Context, target string, src net.IP) (net.IP, error) {
	if ip := net.ParseIP(target); ip != nil {
		if ip.IsLoopback() || ip.IsUnspecified() {
			return nil, errors.New("loopback addresses are not allowed")
		}
		if src != nil && Family(src) != Family(ip) {
			return nil, fmt.Errorf("the source address is %s but the destination is %s", Family(src), Family(ip))
		}
		return ip, nil
	}
	rctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(rctx, "ip", target)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be resolved here: %v", target, err)
	}
	var pick net.IP
	usable := false
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsUnspecified() {
			continue
		}
		usable = true
		if src == nil || Family(ip) == Family(src) {
			if pick == nil || (ip.To4() != nil && pick.To4() == nil) { // IPv4 first, like most tools
				pick = ip
			}
		}
	}
	switch {
	case pick == nil && usable:
		return nil, fmt.Errorf("%s has no %s address", target, Family(src))
	case pick == nil:
		return nil, fmt.Errorf("%s has no usable address here (loopback is not allowed)", target)
	}
	return pick, nil
}

func Family(ip net.IP) string {
	if ip.To4() != nil {
		return "IPv4"
	}
	return "IPv6"
}

func ownAddr(ip net.IP) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}
