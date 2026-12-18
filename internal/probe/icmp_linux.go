package probe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"
)

func Ping(ctx context.Context, ip net.IP, timeout time.Duration) (time.Duration, error) {
	return PingFrom(ctx, ip, nil, timeout)
}

func PingFrom(ctx context.Context, ip, src net.IP, timeout time.Duration) (time.Duration, error) {
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) < timeout {
		timeout = time.Until(dl)
	}
	v6 := ip.To4() == nil
	if c, err := pingSocket(v6, src); err == nil {
		defer c.Close()
		lastMethod.Store("ping socket")
		return exchange(c, &net.UDPAddr{IP: ip}, ip, v6, 0, false, timeout)
	} else if !denied(err) {
		return 0, &SetupError{Err: fmt.Errorf("cannot open a ping socket: %w", err)}
	}
	network, laddr := "ip4:icmp", "0.0.0.0"
	if v6 {
		network, laddr = "ip6:ipv6-icmp", "::"
	}
	if src != nil {
		laddr = src.String()
	}
	c, err := net.ListenPacket(network, laddr)
	switch {
	case err != nil && denied(err):
		return 0, &SetupError{Denied: true, Err: errors.New("pings cannot be sent: the system refuses ping sockets for this user " +
			"(sysctl net.ipv4.ping_group_range) and the process lacks CAP_NET_RAW")}
	case err != nil:
		return 0, &SetupError{Err: fmt.Errorf("cannot open a ping socket: %w", err)}
	}
	defer c.Close()
	lastMethod.Store("raw socket")
	id := uint16(os.Getpid()) ^ uint16(pingSeq.Load()>>16)
	return exchange(c, &net.IPAddr{IP: ip}, ip, v6, id, true, timeout)
}

func denied(err error) bool {
	return errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EPROTONOSUPPORT)
}

func pingSocket(v6 bool, src net.IP) (net.PacketConn, error) {
	family, proto := syscall.AF_INET, syscall.IPPROTO_ICMP
	s4 := &syscall.SockaddrInet4{}
	var sa syscall.Sockaddr = s4
	if v6 {
		s6 := &syscall.SockaddrInet6{}
		if src != nil {
			copy(s6.Addr[:], src.To16())
		}
		family, proto, sa = syscall.AF_INET6, syscall.IPPROTO_ICMPV6, s6
	} else if src != nil {
		copy(s4.Addr[:], src.To4())
	}
	fd, err := syscall.Socket(family, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, proto)
	if err != nil {
		return nil, err
	}
	if err := syscall.Bind(fd, sa); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "icmp")
	defer f.Close()
	return net.FilePacketConn(f)
}
