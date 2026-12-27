package master

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"coremon/internal/rcvproto"
)

// The state of a device (OK, Attention, Problem, Down) as the website and the
// Receiver show it, and the totals of the health bar. No state means it can't
// be told: maintenance, unreachable, pending, or no results yet.

const (
	stateOK        = "ok"
	stateAttention = "att"
	stateProblem   = "prob"
	stateDown      = "down"
	stateOff       = "off" // not answering, and allowed to be off
)

type stateReason struct {
	T string `json:"t"`
	C string `json:"c"` // c-red or c-amber
}

type devState struct {
	S       string        `json:"s"`
	Reasons []stateReason `json:"reasons"`
}

func makeState(down bool, red, amber []string) *devState {
	d := &devState{S: stateOK, Reasons: []stateReason{}}
	for _, t := range red {
		d.Reasons = append(d.Reasons, stateReason{t, "c-red"})
	}
	for _, t := range amber {
		d.Reasons = append(d.Reasons, stateReason{t, "c-amber"})
	}
	switch {
	case down:
		d.S = stateDown
	case len(red) > 0:
		d.S = stateProblem
	case len(amber) > 0:
		d.S = stateAttention
	}
	return d
}

func moreDown(n int) string {
	if n > 1 {
		return fmt.Sprintf(" (+%d more down)", n-1)
	}
	return ""
}

// A device that can be switched off is only ever OK or off.
func (v *agentView) state() *devState {
	st := v.stateNow()
	if !v.CanBeOff || v.Maint != nil || v.Status == StatusPending {
		return st
	}
	if st == nil && v.BelowMin && !v.Online {
		st = &devState{S: stateDown}
	}
	if st == nil {
		return nil
	}
	if st.S == stateDown {
		return &devState{S: stateOff, Reasons: []stateReason{}}
	}
	return makeState(false, nil, nil)
}

func (v *agentView) stateNow() *devState {
	if v.Maint != nil || v.Unreach != nil || v.Status == StatusPending || v.BelowMin {
		return nil
	}
	local := v.Monitor == "local"
	L := v.Checks
	if local {
		L = v.Local
	}
	noProbe := L != nil && L.Probe != nil && L.Probe.State != "ok"
	var red, amber []string
	down := false
	if local {
		if noProbe || !L.Checked {
			return nil
		}
		if down = !L.Up; down && L.Ping {
			red = append(red, "no answer to ping")
		} else if down {
			red = append(red, "no service answers")
		}
	} else if down = !v.Online; down {
		red = append(red, "agent not connected")
	}
	if L != nil && !noProbe {
		n := L.SvcDown
		pingDown := !local && L.Ping && L.PingInfo != nil && L.PingInfo.Checked && !L.PingInfo.Up
		if pingDown {
			n++
		}
		switch f := L.SvcFail; {
		case n == 0:
		case f != nil && f.Error != "":
			red = append(red, f.Name+": "+f.Error+moreDown(n))
		case f != nil:
			red = append(red, f.Name+" down"+moreDown(n))
		case pingDown:
			red = append(red, "ping: no answer")
		default:
			red = append(red, plural(n, "service")+" down")
		}
	}
	if !local {
		if v.Vulns != nil && v.Vulns.Badge > 0 {
			red = append(red, plural(v.Vulns.Badge, "serious CVE"))
		}
		if h := v.Facts.Health; h != nil && h.FailedCount > 0 {
			n := h.FailedCount
			var names []string
			for _, u := range h.Failed {
				if slices.Contains(v.IgnoredUnits, u) {
					n--
				} else {
					names = append(names, u)
				}
			}
			if n > 0 {
				t := plural(n, "failed systemd service")
				if len(names) > 0 {
					t += ": " + strings.Join(names[:min(3, len(names))], ", ")
				}
				red = append(red, t)
			}
		}
		if u := v.Updates; u != nil {
			if u.Total > 0 {
				t := plural(u.Total, "update")
				if u.Security > 0 {
					t += fmt.Sprintf(" (%d security)", u.Security)
				}
				amber = append(amber, t)
			}
			if u.RebootRequired {
				amber = append(amber, "reboot required")
			}
		}
		if v.CoreLatest != "" && v.CoreVersion != "" && !v.CoreIsLatest {
			amber = append(amber, "agent "+v.CoreLatest+" available")
		}
	}
	if L != nil && !noProbe {
		n := L.SvcRetry
		if L.Ping && L.PingInfo != nil && L.PingInfo.Up && L.PingInfo.Fails > 0 {
			n++
		}
		if n > 0 {
			amber = append(amber, plural(n, "check")+" failed, retrying")
		}
	}
	return makeState(down, red, amber)
}

// A virtual device has a state only when Passive Pushes report on it.
func (v *virtualView) state() *devState {
	L := v.Checks
	if L == nil || L.SvcTotal == 0 {
		return nil
	}
	if L.SvcDown > 0 {
		t := plural(L.SvcDown, "Passive Push")
		if L.SvcDown > 1 {
			t = fmt.Sprintf("%d Passive Pushes", L.SvcDown)
		}
		t += " down"
		if f := L.SvcFail; f != nil {
			t = f.Name + ": down"
			if f.Error != "" {
				t = f.Name + ": " + f.Error
			}
			t += moreDown(L.SvcDown)
		}
		return makeState(false, []string{t}, nil)
	}
	if L.SvcOK > 0 {
		return makeState(false, nil, nil)
	}
	return nil
}

type behindDev struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

type healthTotals struct {
	rcvproto.Health
	ReportOnly int         `json:"report_only"`
	Off        int         `json:"off"` // switched off, as they may be; not in the total
	Behind     []behindDev `json:"behind"`
}

func totalsOf(agents []agentView, virtuals []virtualView, up upstreamView) healthTotals {
	h := healthTotals{Behind: []behindDev{}}
	at := map[string]int{}
	add := func(st *devState, maint bool, un *devRef) {
		if st != nil && st.S == stateOff {
			h.Off++
			return
		}
		h.Total++
		switch {
		case st != nil:
			*map[string]*int{stateOK: &h.OK, stateAttention: &h.Attention, stateProblem: &h.Problem, stateDown: &h.Down}[st.S]++
		case maint:
			h.Maint++
		case un != nil:
			h.Unreachable++
			i, ok := at[un.ID]
			if !ok {
				i = len(h.Behind)
				at[un.ID] = i
				h.Behind = append(h.Behind, behindDev{Name: un.Name})
			}
			h.Behind[i].N++
		default:
			h.Unknown++
		}
	}
	for i := range agents {
		v := &agents[i]
		if v.Status == StatusReportOnly {
			h.ReportOnly++
		}
		if v.Status == StatusPending {
			continue
		}
		add(v.DevState, v.Maint != nil, v.Unreach)
		if u := v.Updates; u != nil && !v.CanBeOff {
			h.Updates += u.Total
			h.Security += u.Security
			if u.RebootRequired {
				h.Reboots++
			}
		}
	}
	for i := range virtuals {
		if v := &virtuals[i]; v.Special == "" && v.Checks != nil && v.Checks.SvcTotal > 0 {
			add(v.DevState, false, v.Unreach)
		}
	}
	if up.Enabled && up.ShowTile {
		h.Net, h.NetState = up.Name, up.State
	}
	return h
}

// The totals for the Receivers, worked out at most once per healthEvery.
var healthEvery = 5 * time.Second

type healthCache struct {
	mu  sync.Mutex
	at  time.Time
	h   rcvproto.Health
	tag string
}

func (s *Server) healthNow() (rcvproto.Health, string) {
	c := &s.health
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tag == "" || time.Since(c.at) >= healthEvery {
		s.st.mu.Lock()
		agents, virtuals, _ := s.deviceViews()
		c.h = totalsOf(agents, virtuals, s.upstreamView()).Health
		s.st.mu.Unlock()
		b, _ := json.Marshal(c.h)
		sum := sha256.Sum256(b)
		c.at, c.tag = time.Now(), hex.EncodeToString(sum[:8])
	}
	return c.h, c.tag
}
