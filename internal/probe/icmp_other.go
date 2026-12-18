//go:build !linux

package probe

// Development builds (not Linux): use the system's ping command.

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func Ping(ctx context.Context, ip net.IP, timeout time.Duration) (time.Duration, error) {
	return PingFrom(ctx, ip, nil, timeout)
}

func PingFrom(ctx context.Context, ip, src net.IP, timeout time.Duration) (time.Duration, error) {
	args := []string{"-c", "1", "-W", strconv.Itoa(max(1, int(timeout/time.Second)))}
	if runtime.GOOS == "windows" {
		args = []string{"-n", "1", "-w", strconv.Itoa(int(timeout / time.Millisecond))}
		if src != nil {
			args = append(args, "-S", src.String())
		}
	}
	cmd := exec.CommandContext(ctx, "ping", append(args, ip.String())...)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	rtt := time.Since(start)
	lastMethod.Store("ping command")
	if err != nil || !strings.Contains(strings.ToLower(string(out)), "ttl=") {
		return 0, fmt.Errorf("no answer within %s", timeout)
	}
	return rtt, nil
}
