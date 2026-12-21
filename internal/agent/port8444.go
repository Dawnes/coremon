package agent

// TRANSITION-8444: masters now serve agents on their device port (8444) and
// tell an agent that still comes in on the website port which port to use.
// The agent tries it and, when the master answers there, saves the new
// address. It tries again at most once an hour. All of this goes when the
// website port stops serving agents.

import (
	"context"
	"log"
	"net"
	"net/url"
	"strconv"
	"time"
)

const portRetry = time.Hour

func (a *Agent) movePort(ctx context.Context, port int) {
	if port < 1 || port > 65535 || time.Since(a.portTried) < portRetry {
		return
	}
	a.portTried = time.Now()
	a.mu.Lock()
	cur := a.cfg.MasterURL
	a.mu.Unlock()
	u, err := url.Parse(cur)
	if err != nil || u.Hostname() == "" || u.Port() == strconv.Itoa(port) {
		return
	}
	next := "https://" + net.JoinHostPort(u.Hostname(), strconv.Itoa(port))
	pins, _ := a.cl.getPins()
	test := newSealedClient(next, pins, a.agentKey)
	test.setAgentID(a.id.AgentID)
	if err := test.postJSON(ctx, "/api/agent/hello", struct{}{}, nil, 20*time.Second); err != nil {
		log.Printf("master port %d not reachable yet (%v); staying on %s", port, err, cur)
		return
	}
	a.mu.Lock()
	a.cfg.MasterURL = next
	err = saveConfig(a.opt.ConfigPath, a.cfg)
	a.mu.Unlock()
	if err != nil {
		log.Printf("could not save the new master address %s: %v", next, err)
		return
	}
	a.cl.setBase(next)
	log.Printf("master address changed to %s", next)
}
