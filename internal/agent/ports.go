package agent

// Detailed scan for the master (CmdPortScan): the agentless devices this
// agent checks, with the port list, wait and limit the master sends.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"coremon/internal/probe"
	"coremon/internal/proto"
)

const maxScanAtOnce = 32

func portScan(ctx context.Context, p proto.PortScanParams) (*proto.PortScanResult, error) {
	if len(p.Ports) == 0 || len(p.Ports) > probe.MaxScanPorts {
		return nil, fmt.Errorf("1 to %d ports", probe.MaxScanPorts)
	}
	if len(p.Targets) > probe.MaxScanTargets {
		return nil, fmt.Errorf("at most %d devices at once", probe.MaxScanTargets)
	}
	timeout := time.Duration(min(max(p.TimeoutMs, 200), 5000)) * time.Millisecond
	sem := make(chan struct{}, min(max(p.AtOnce, 1), maxScanAtOnce))
	out := &proto.PortScanResult{Hosts: []proto.PortHost{}}
	for _, t := range p.Targets {
		h := proto.PortHost{ID: t.ID, Open: []int{}}
		ip, err := probe.Resolve(ctx, t.Address, 5*time.Second)
		if err != nil {
			h.Error = err.Error()
		} else {
			h.IP = ip.String()
			h.Open = probe.OpenPorts(ctx, ip, p.Ports, timeout, sem)
		}
		if ctx.Err() != nil {
			return nil, errors.New("the scan did not finish in time")
		}
		out.Hosts = append(out.Hosts, h)
	}
	return out, nil
}
