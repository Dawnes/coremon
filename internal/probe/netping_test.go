package probe

import (
	"context"
	"net"
	"strings"
	"testing"
)

func TestResolveTargetFamily(t *testing.T) {
	ctx := context.Background()
	if _, err := resolveTarget(ctx, "8.8.8.8", net.ParseIP("fd00::1")); err == nil || !strings.Contains(err.Error(), "the source address is IPv6 but the destination is IPv4") {
		t.Errorf("v6 source, v4 target: %v", err)
	}
	if _, err := resolveTarget(ctx, "2001:db8::1", net.ParseIP("192.168.1.2")); err == nil || !strings.Contains(err.Error(), "IPv4 but the destination is IPv6") {
		t.Errorf("v4 source, v6 target: %v", err)
	}
	if ip, err := resolveTarget(ctx, "192.0.2.7", net.ParseIP("192.168.1.2")); err != nil || ip.String() != "192.0.2.7" {
		t.Errorf("same family: %v %v", ip, err)
	}
	for _, x := range []string{"127.0.0.1", "::1", "0.0.0.0"} {
		if _, err := resolveTarget(ctx, x, nil); err == nil {
			t.Errorf("%s accepted", x)
		}
	}
}
