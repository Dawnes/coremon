package master

// The "UPS alert" event. Its items are the problems the UPS has, worst
// first, so a problem that comes on top of the others is a new message; the
// limit of the UPS battery metric is one of them.
// Battery low and shutting down make it an emergency, which can bring in
// rules that did not match before.

import (
	"slices"
	"time"

	"coremon/internal/probe"
)

const (
	upsStale    = 180 // seconds without a check: the last state says nothing anymore
	upsNoAnswer = "answer"
	upsLowItem  = "charge"
)

// setUPS: bat is the UPS battery metric, or nil.
func (c *ntfCond) setUPS(v, bat *serviceView, now int64) {
	c.What = v.Name + " on " + c.Name
	if !v.Checked || now-v.LastCheck > upsStale {
		c.Known = false
		return
	}
	if v.UPSNow != nil {
		c.Detail = probe.UPSText(v.UPSNow) + "."
	}
	low := bat != nil && bat.Checked && !bat.Up
	if v.Up && !low {
		return
	}
	c.Down, c.Since = true, v.Since
	if v.Up || (low && bat.Since < v.Since) {
		c.Since = bat.Since
	}
	why := failText("", v.LastError)
	if v.UPSNow == nil && !v.Up {
		c.Items = []ntfItem{{ID: upsNoAnswer, Name: "no answer", Why: why}}
		c.Detail = "No answer from the UPS: " + why + "."
		return
	}
	if !v.Up {
		for _, p := range probe.UPSProblems(v.UPSNow) {
			c.Items = append(c.Items, ntfItem{ID: p.Key, Name: p.Text, Why: why})
			if p.Key == "LB" || p.Key == "FSD" {
				c.Sev = sevEmergency
			}
		}
	}
	if low {
		c.Items = append(c.Items, ntfItem{ID: upsLowItem, Name: "battery below " + num(bat.Limit) + "%", Why: failText("", bat.LastError)})
	}
	if len(c.Items) == 0 {
		c.Items = []ntfItem{{ID: "other", Name: "a problem", Why: why}}
	}
}

func (c *ntfCond) hasItem(id string) bool {
	return slices.ContainsFunc(c.Items, func(it ntfItem) bool { return it.ID == id })
}

func (c *ntfCond) hasNew(p *ntfCond) bool {
	return slices.ContainsFunc(c.Items, func(it ntfItem) bool { return !p.hasItem(it.ID) })
}

// upsWorse handles a UPS that was down already. Problems that are gone may be
// reported again later; the percentage is left out, it can hover around its
// limit. It returns the incident and the endpoints that just got a message.
func (n *notifyState) upsWorse(cfg *NotifySettings, key string, c, p *ntfCond, inc *ntfIncident, at time.Time) (*ntfIncident, map[string]bool) {
	done := map[string]bool{}
	if inc != nil && !c.hasItem(upsNoAnswer) {
		for id := range inc.Seen {
			if id != upsLowItem && !c.hasItem(id) {
				delete(inc.Seen, id)
			}
		}
	}
	if c.Sev <= p.Sev && (inc != nil || !c.hasNew(p)) {
		return inc, done
	}
	ts := at.Unix()
	fresh := inc == nil
	if fresh {
		inc = newIncident(c, ts)
	}
	for _, r := range cfg.Rules {
		if ok, _ := r.matchWhy(c, at, cfg.loc()); !ok {
			continue
		}
		if !r.Daily && !slices.ContainsFunc(inc.Tracks, func(t *ntfTrack) bool { return t.Rule == r.ID }) {
			t := &ntfTrack{Rule: r.ID, Due: ts + int64(r.Wait)*60}
			inc.Tracks = append(inc.Tracks, t)
			if r.Wait == 0 {
				t.Sent, t.Next = true, ts+int64(r.Repeat)*60
				var to []RuleSend
				for _, s := range r.Send {
					if !done[s.Target] {
						done[s.Target], inc.SentTo[s.Target] = true, true
						to = append(to, s)
					}
				}
				n.sendTo(cfg, r, to, key, c, "down", inc, at, 0)
			}
		}
		if r.Stop {
			break
		}
	}
	if len(inc.Tracks) == 0 {
		return nil, done
	}
	if fresh {
		n.inc[key] = inc
	}
	return inc, done
}

func (c *ntfCond) upsText(kind string, inc *ntfIncident, remind, since, grp string, down []string) (title, body string, tags []string) {
	switch kind {
	case "up":
		return c.What + ": back to normal", joinText(c.Detail, "It lasted "+since+".") + grp, []string{"green_circle"}
	case "remind":
		return c.What + ": still " + c.Items[0].Name, joinText(c.Detail, remind) + grp, []string{"repeat"}
	case "also":
		for _, it := range c.Items {
			if _, ok := inc.Seen[it.ID]; !ok {
				return c.What + ": " + it.Name, joinText(c.Detail, "For "+since+" now.") + grp, down
			}
		}
	}
	return c.stateTitle(), c.Detail + grp, down
}

func joinText(a, b string) string {
	if a == "" {
		return b
	}
	return a + " " + b
}
