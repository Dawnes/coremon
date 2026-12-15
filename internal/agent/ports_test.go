package agent

import (
	"context"
	"net"
	"testing"

	"coremon/internal/proto"
)

func TestPortScan(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	open := l.Addr().(*net.TCPAddr).Port
	gone, _ := net.Listen("tcp", "127.0.0.1:0")
	shut := gone.Addr().(*net.TCPAddr).Port
	gone.Close()

	r, err := portScan(context.Background(), proto.PortScanParams{
		Targets: []proto.PortTarget{{ID: "l_1", Address: "127.0.0.1"}, {ID: "l_2", Address: "no-such-name.invalid"}},
		Ports:   []int{shut, open}, TimeoutMs: 500, AtOnce: 99,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Hosts) != 2 || r.Hosts[0].IP != "127.0.0.1" || len(r.Hosts[0].Open) != 1 || r.Hosts[0].Open[0] != open {
		t.Fatalf("result: %+v", r)
	}
	if r.Hosts[1].Error == "" || len(r.Hosts[1].Open) != 0 {
		t.Errorf("unknown name: %+v", r.Hosts[1])
	}
	if _, err := portScan(context.Background(), proto.PortScanParams{Targets: []proto.PortTarget{{ID: "x", Address: "127.0.0.1"}}}); err == nil {
		t.Error("no ports accepted")
	}
}
