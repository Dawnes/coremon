package master

// One message per outage. A device that goes down behind another one
// ("Connected via") is held back until it is clear whether the one above it
// works. If that one is down too, a single message about the topmost device
// that is down tells how many are affected; if it is in maintenance or can be
// switched off, nothing is sent. A device that is still down some minutes after the outage ended
// gets its own message after all.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	groupWait = 60  // seconds to collect the affected devices before the message
	aboveWait = 300 // the longest wait for a check of the device above
	backWait  = 180 // after the outage: time for the devices behind it to answer again
	groupList = 5   // names in a message
)

type ntfHold struct {
	From, Back int64 // when it went down; when the outage above it ended
	Cause      string
	Name       string // the cause's
	Old        []ntfItem
	In         *ntfIncident // the outage it was added to
	Logged     string
}

// ---- where a device stands ----

// lastOK tells when a device last proved that it works; 0 while its checks
// fail without a verdict yet.
func (s *Server) lastOK(id string) int64 {
	if d := s.st.st.Locals[id]; d != nil {
		lv := s.checksView(&d.Checks, false, false)
		switch {
		case lv.LastCheck == 0 && lv.Fails == 0, lv.Probe != nil && lv.Probe.State != "ok":
			return math.MaxInt64 // not checked: it can never tell
		case lv.Fails > 0 || lv.SvcRetry > 0:
			return 0
		}
		return lv.LastCheck
	}
	if a := s.st.st.Agents[id]; a != nil {
		return a.LastSeen
	}
	return math.MaxInt64
}

func (s *Server) placeCond(c *ntfCond, below map[string]bool, now int64) {
	if c == nil || (!c.Down && c.Known) {
		return
	}
	if b := s.blockedBy(c.Dev, now); b != nil {
		c.Cause, c.Behind, c.CauseOff = b.ID, b.Name, s.canBeOff(b.ID)
		c.CauseMaint = c.CauseOff || s.inMaint(b.ID)
	}
	c.Below = below[c.Dev] && s.failing(c.Dev, now)
	seen := map[string]bool{c.Dev: true}
	for x := s.viaOf(c.Dev); x != "" && !seen[x]; x = s.viaOf(x) {
		seen[x] = true
		if v := s.st.st.Virtuals[x]; v != nil {
			if v.Special != "" {
				break
			}
			continue
		}
		if !s.inMaint(x) && !s.failing(x, now) {
			c.Above, c.AboveOK = true, s.lastOK(x)
			break
		}
	}
}

func (s *Server) withBelow() map[string]bool {
	out := map[string]bool{}
	up := func(id string) {
		for x := s.viaOf(id); x != "" && !out[x]; x = s.viaOf(x) {
			out[x] = true
		}
	}
	for id := range s.st.st.Agents {
		up(id)
	}
	for id := range s.st.st.Locals {
		up(id)
	}
	for id := range s.st.st.Virtuals {
		up(id)
	}
	return out
}

func (c *ntfCond) noContact() bool {
	switch c.Event {
	case "agent", "ping", "service":
		return true
	case "ups":
		return c.hasItem(upsNoAnswer)
	}
	return false
}

func causeKey(conds map[string]*ntfCond, dev string) string {
	for _, ev := range []string{"agent", "ping", "service"} {
		if c := conds[ev+":"+dev]; c != nil && c.Down {
			return ev + ":" + dev
		}
	}
	return ""
}

// ---- holding back ----

func (n *notifyState) begin(cfg *NotifySettings, key string, c *ntfCond, old []ntfItem, at time.Time) {
	if !c.noContact() || (c.Cause == "" && !c.Above && !c.Below) {
		n.open(cfg, key, c, old, at, at.Unix())
		return
	}
	if n.hold == nil {
		n.hold = map[string]*ntfHold{}
	}
	n.hold[key] = &ntfHold{From: at.Unix(), Old: old}
}

// gather puts the held devices on the condition of the device that causes
// their outage, and returns their keys per cause.
func (n *notifyState) gather(conds map[string]*ntfCond) map[string][]string {
	out := map[string][]string{}
	for key := range n.hold {
		c := conds[key]
		if c == nil || c.Cause == "" || (!c.Down && c.Known) {
			continue
		}
		c.Held, c.By = true, ""
		if k := causeKey(conds, c.Cause); k != "" && !c.CauseMaint {
			c.By = k
			out[k] = append(out[k], key)
		} else if !c.CauseMaint {
			c.Held, c.Cause = false, ""
		}
	}
	for k, keys := range out {
		sort.Strings(keys)
		cc, devs := conds[k], map[string]string{}
		for _, key := range keys {
			c := conds[key]
			devs[c.Dev] = c.Name
			cc.TopSev = max(cc.TopSev, c.Sev)
		}
		cc.Affected = sortedNames(devs)
		if inc := n.inc[k]; inc != nil {
			inc.TopSev = max(inc.TopSev, cc.TopSev)
			cc.TopSev = inc.TopSev
			for id, name := range devs {
				inc.Hit[id] = name
			}
		}
	}
	return out
}

func (n *notifyState) group(cfg *NotifySettings, conds map[string]*ntfCond, at time.Time) {
	ts := at.Unix()
	kids := n.gather(conds)
	n.endOutages(cfg, conds, at)

	var ready []string
	for key, h := range n.hold {
		c := conds[key]
		if c == nil {
			delete(n.hold, key) // gone, or in maintenance
			continue
		}
		age := ts - h.From
		switch {
		case c.Cause != "":
			h.Cause, h.Name, h.Back = c.Cause, c.Behind, 0
			if c.CauseMaint {
				n.logHeld(cfg, c, h, at, map[bool]string{true: ", which is switched off", false: ", which is in maintenance"}[c.CauseOff])
			}
		case !c.Known:
		case h.Cause != "":
			if h.Back == 0 {
				h.Back = ts
			}
			if ts-h.Back >= backWait {
				ready = append(ready, key)
			}
		case age >= aboveWait || ((!c.Above || c.AboveOK > h.From) && (!c.Below || age >= groupWait)):
			ready = append(ready, key)
		}
	}
	sort.Strings(ready)
	for _, key := range ready {
		h := n.hold[key]
		delete(n.hold, key)
		n.open(cfg, key, conds[key], h.Old, at, h.From)
	}

	for _, k := range sortedKeys(kids) {
		if n.hold[k] != nil {
			continue // the device above is still being looked at itself
		}
		oldest := ts
		for _, key := range kids[k] {
			oldest = min(oldest, n.hold[key].From)
		}
		if ts-oldest < groupWait {
			continue
		}
		c, inc := conds[k], n.inc[k]
		if inc == nil {
			inc = newIncident(c, ts)
			n.inc[k] = inc
		}
		for _, key := range kids[k] {
			if h := n.hold[key]; h.In != inc {
				h.In = inc
				n.join(cfg, inc, conds[key], h, at)
			}
		}
		n.gather(conds)
		n.nowAffected(cfg, k, c, inc, at)
		n.progress(cfg, k, c, inc, at)
	}
}

// join adds the rules that would have sent a held message to the outage.
func (n *notifyState) join(cfg *NotifySettings, inc *ntfIncident, c *ntfCond, h *ntfHold, at time.Time) {
	for _, r := range cfg.Rules {
		if ok, _ := r.matchWhy(c, time.Unix(h.From, 0), cfg.loc()); !ok {
			continue
		}
		if !r.Daily {
			due, have := h.From+int64(r.Wait)*60, false
			for _, t := range inc.Tracks {
				have = have || t.Rule == r.ID
			}
			if !have {
				inc.Tracks, inc.Joined = append(inc.Tracks, &ntfTrack{Rule: r.ID, Due: due, Joined: true}), true
			}
		}
		if r.Stop {
			break
		}
	}
	n.logHeld(cfg, c, h, at, "")
}

func (n *notifyState) logHeld(cfg *NotifySettings, c *ntfCond, h *ntfHold, at time.Time, more string) {
	if h.Logged == h.Cause+more {
		return
	}
	h.Logged = h.Cause + more
	for _, r := range cfg.Rules {
		if ok, _ := r.matchWhy(c, time.Unix(h.From, 0), cfg.loc()); ok && !r.Daily {
			title, body, _ := c.text("down", newIncident(c, at.Unix()), at, 0, 0)
			n.logEntry(notifyLogEntry{At: at.Unix(), Event: c.Event, Dev: c.Dev, Rule: r.Name, Title: title, Body: body, Status: "held", Error: "behind " + h.Name + more})
			return
		}
	}
}

// nowAffected: the message about the device above went out before anything
// behind it was affected.
func (n *notifyState) nowAffected(cfg *NotifySettings, key string, c *ntfCond, inc *ntfIncident, at time.Time) {
	if inc.Told || len(c.Affected) == 0 {
		return
	}
	done := map[string]bool{}
	for _, t := range inc.Tracks {
		r := cfg.rule(t.Rule)
		if r == nil || !r.On || !t.Sent {
			continue
		}
		var to []RuleSend
		for _, s := range t.sends(r, inc) {
			if !done[s.Target] {
				done[s.Target] = true
				to = append(to, s)
			}
		}
		n.sendTo(cfg, r, to, key, c, "also", inc, at, 0)
		inc.Told = true
	}
}

// endOutages sends the recovery once every affected device answers again, or
// after backWait with the ones that do not.
func (n *notifyState) endOutages(cfg *NotifySettings, conds map[string]*ntfCond, at time.Time) {
	var keys []string
	for key, inc := range n.inc {
		if inc.Back > 0 {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		c, inc := conds[key], n.inc[key]
		if c.Down {
			inc.Back = 0
			continue
		}
		left := map[string]string{}
		for k := range n.hold {
			if x := conds[k]; x != nil && inc.Hit[x.Dev] != "" {
				left[x.Dev] = x.Name
			}
		}
		if len(left) > 0 && at.Unix()-inc.Back < backWait {
			continue
		}
		c.Affected, c.TopSev = sortedNames(left), inc.TopSev
		n.recovered(cfg, key, c, inc, at)
		delete(n.inc, key)
	}
}

// mayAdd: a service that fails on top of others waits for the device above too.
func (c *ntfCond) mayAdd(inc *ntfIncident, ts int64) bool {
	if !c.noContact() {
		return true
	}
	if c.Cause != "" {
		inc.Blocked, inc.NewAt = ts, 0
		return false
	}
	fresh := false
	for _, it := range c.Items {
		if _, ok := inc.Seen[it.ID]; !ok {
			fresh = true
		}
	}
	if !fresh {
		inc.NewAt = 0
		return true
	}
	if inc.NewAt == 0 {
		inc.NewAt = ts
	}
	if inc.Blocked > 0 && ts-inc.Blocked < backWait {
		return false
	}
	return !c.Above || c.AboveOK > inc.NewAt || ts-inc.NewAt >= aboveWait
}

func (t *ntfTrack) sends(r *NotifyRule, inc *ntfIncident) []RuleSend {
	if inc.Joined {
		return t.To // nobody gets it twice
	}
	return r.Send
}

// ---- the texts ----

func (c *ntfCond) groupText(kind string, inc *ntfIncident, remind, since, grp string, down []string) (title, body string, tags []string) {
	hit := plural(len(c.Affected), "device") + " affected"
	list := " Affected: " + nameList(c.Affected) + "."
	why := c.Why
	if len(c.Items) > 0 {
		why = "Down: " + c.itemList() + "."
	}
	switch kind {
	case "up":
		title, body = c.Name+" is back", "It was down for "+since+"."
		all, left := len(inc.Hit), len(c.Affected)
		switch {
		case left > 0 && left >= all:
			title += ", but " + plural(all, "device") + " still down"
			body += " No answer: " + nameList(c.Affected) + "."
		case left > 0:
			title += fmt.Sprintf(", %d of %d devices answer again", all-left, all)
			body += " Still no answer: " + nameList(c.Affected) + "."
		case all == 1:
			title += ", the affected device answers again"
		default:
			title += fmt.Sprintf(", all %d devices answer again", all)
		}
		return title, body + grp, []string{"green_circle"}
	case "remind":
		return c.Name + " is still down, " + hit, remind + list + grp, []string{"repeat"}
	case "also":
		return c.Name + " is still down, now " + hit, strings.TrimSpace(why+list) + grp, down
	}
	return c.Name + " is down, " + hit, strings.TrimSpace(why+list) + grp, down
}

func nameList(names []string) string {
	if len(names) > groupList {
		return strings.Join(names[:groupList-1], ", ") + fmt.Sprintf(" and %d more", len(names)-groupList+1)
	}
	return strings.Join(names, ", ")
}

func sortedNames(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, name := range m {
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

func sortedKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
