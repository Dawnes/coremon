package master

// The events the notification router works with: what is down or waiting
// per device, and the message texts. Services and the disk and memory
// checks are one incident per device, the UPS is one of its own (see
// notifyups.go); updates are counted every 5 minutes.

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"coremon/internal/probe"
)

func (s *Server) notifyConds(now time.Time, full bool) map[string]*ntfCond {
	ts := now.Unix()
	cfg := &NotifySettings{TZ: s.st.st.Settings.TimeZone}
	out := map[string]*ntfCond{}
	group := func(id string) string {
		if g := s.st.group(id); g != nil {
			return g.Name
		}
		return ""
	}
	base := func(event, id, name, gid string, sev map[string]int) *ntfCond {
		c := &ntfCond{Event: event, Dev: id, Name: name, GroupID: gid, Group: group(gid), Known: true, Sev: s.sevOf(event, sev, gid)}
		out[event+":"+id] = c
		return c
	}
	services := func(id, name, gid string, sev map[string]int, ch *Checks, devDown, noReadings bool) {
		if ch == nil || len(ch.Services) == 0 {
			return
		}
		svc, res := base("service", id, name, gid, sev), base("resource", id, name, gid, sev)
		if i := slices.IndexFunc(ch.Services, func(sv *Service) bool { return sv.Method == probe.MethodNUT && !sv.Paused }); i >= 0 {
			ups := base("ups", id, name, gid, sev)
			if lv := s.checksView(ch, true, noReadings); devDown || i >= len(lv.Services) {
				ups.Known = false
			} else {
				var bat *serviceView
				if j := slices.IndexFunc(ch.Services, func(sv *Service) bool { return sv.isBattery() && !sv.Paused }); j >= 0 {
					bat = &lv.Services[j]
				}
				ups.setUPS(&lv.Services[i], bat, ts)
			}
		}
		for _, sv := range ch.Services {
			if sv.isHealth() && !sv.Paused {
				ev := map[bool]string{true: "backup", false: "storage"}[sv.Method == methodBackups]
				c := out[ev+":"+id]
				if c == nil {
					c = base(ev, id, name, gid, sev)
				}
				v := s.serviceView(sv, ts, false)
				v.Checked = v.Checked && !noReadings
				c.addHealth(sv, &v)
			}
		}
		if devDown {
			svc.Known, res.Known = false, false // the device event covers it
			return
		}
		lv := s.checksView(ch, true, noReadings)
		for i, sv := range ch.Services {
			if sv.Paused || i >= len(lv.Services) || sv.isOSSupport() || sv.isHealth() || sv.Method == metricLoad || sv.Method == probe.MethodNUT || sv.isBattery() {
				continue
			}
			v := lv.Services[i]
			if !v.Checked || v.Up {
				continue
			}
			c := svc
			if sv.Method == metricDisk || sv.Method == metricMem {
				c = res
			}
			c.Items = append(c.Items, ntfItem{ID: sv.ID, Name: v.Name, Why: failText(v.Failed, v.LastError)})
			if c.Since == 0 || (v.Since > 0 && v.Since < c.Since) {
				c.Since = v.Since
			}
		}
		for _, c := range []*ntfCond{svc, res} {
			sort.Slice(c.Items, func(i, j int) bool { return strings.ToLower(c.Items[i].Name) < strings.ToLower(c.Items[j].Name) })
			c.Down = len(c.Items) > 0
		}
	}
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending || a.Maint != nil || a.Removing || a.CanBeOff {
			continue
		}
		on := s.online(a, ts)
		c := base("agent", a.ID, a.Name, a.GroupID, a.Sev)
		if !on {
			c.Down, c.Since = true, a.LastSeen
			c.Why = "No contact from its agent since " + clockText(cfg, a.LastSeen) + "."
		}
		if agentHasChecks(a) {
			services(a.ID, a.Name, a.GroupID, a.Sev, a.Checks, !on, !on)
		}
		upd, sec := base("updates", a.ID, a.Name, a.GroupID, a.Sev), base("security", a.ID, a.Name, a.GroupID, a.Sev)
		rbt := base("reboot", a.ID, a.Name, a.GroupID, a.Sev)
		var u struct {
			updatesSummary
			RebootPkgs []string `json:"reboot_pkgs"`
		}
		raw, ok := a.State["updates"]
		if !full || !ok || s.belowMin(a) || json.Unmarshal(raw, &u) != nil || u.CheckedAt == 0 {
			upd.Known, sec.Known, rbt.Known = false, false, false
			continue
		}
		rbt.Down = u.RebootRequired
		if len(u.RebootPkgs) > 0 {
			rbt.Why = "For: " + strings.Join(u.RebootPkgs, ", ") + "."
		}
		if u.SecurityFromCVE {
			u.Security = 0
			if v := s.vulnsFor(a, false); v != nil {
				u.Security = min(v.fixPkgs, u.Total)
			}
		}
		upd.Count, upd.Down = u.Total, u.Total > 0
		sec.Count, sec.Down = u.Security, u.Security > 0
	}
	for _, l := range s.st.st.Locals {
		if l.Maint != nil || l.CanBeOff {
			continue
		}
		pingDown := false
		if l.Checks.pinging() {
			c := base("ping", l.ID, l.Name, l.GroupID, l.Sev)
			c.Known = l.Checks.Checked
			if l.Checks.Checked && !l.Checks.Up {
				pingDown = true
				c.Down, c.Since = true, l.Checks.Since
				c.Why = fmt.Sprintf("No reply to %d pings in a row.", l.Checks.Fails)
				if e := strings.TrimSuffix(strings.TrimSpace(l.Checks.LastError), "."); e != "" && !strings.HasPrefix(e, "no reply") {
					c.Why = fmt.Sprintf("No reply to %d pings in a row: %s.", l.Checks.Fails, e)
				}
			}
		}
		services(l.ID, l.Name, l.GroupID, l.Sev, &l.Checks, pingDown, false)
	}
	for _, v := range s.st.st.Virtuals {
		if v.Special == "" {
			services(v.ID, v.Name, v.GroupID, v.Sev, v.Checks, false, false)
		}
	}
	below := s.withBelow()
	for _, c := range out {
		if c.noContact() {
			s.placeCond(c, below, ts)
			if c.Event == "ups" && c.Cause != "" {
				c.Known = false // no answer says nothing about the UPS
			}
		}
	}
	return out
}

func failText(step, err string) string {
	err = strings.TrimSuffix(strings.TrimSpace(err), ".")
	switch {
	case step != "" && err != "":
		return "failed at " + step + ": " + err
	case step != "":
		return "failed at " + step
	case err != "":
		return err
	}
	return "no answer"
}

func (c *ntfCond) itemList() string {
	var parts []string
	for _, it := range c.Items {
		parts = append(parts, it.Name+" ("+it.Why+")")
	}
	return strings.Join(parts, "; ")
}

func (c *ntfCond) stateTitle() string {
	switch c.Event {
	case "agent":
		return c.Name + map[bool]string{true: ": agent still disconnected", false: ": agent connected"}[c.Down]
	case "ping":
		return c.Name + map[bool]string{true: ": still no ping answer", false: " answers pings"}[c.Down]
	case "service":
		if c.Down {
			return c.Name + ": " + plural(len(c.Items), "service") + " down"
		}
		return c.Name + ": all services work"
	case "ups":
		if c.Down && len(c.Items) > 0 {
			return c.What + ": " + c.Items[0].Name
		}
		return c.What + ": back to normal"
	case "resource":
		if c.Down {
			return c.Name + ": " + plural(len(c.Items), "disk or memory check") + " over the limit"
		}
		return c.Name + ": disk and memory within the limits"
	case "storage", "backup":
		return c.healthTitle()
	case "updates":
		return c.Name + ": " + plural(c.Count, "update") + " waiting"
	case "security":
		return c.Name + ": " + plural(c.Count, "critical update") + " waiting"
	case "reboot":
		return c.Name + map[bool]string{true: ": reboot required", false: ": no reboot needed"}[c.Down]
	}
	return c.Name
}

func (c *ntfCond) text(kind string, inc *ntfIncident, at time.Time, nth, max int) (title, body string, tags []string) {
	grp := ""
	if c.Group != "" {
		grp = " Group: " + c.Group + "."
	}
	behind := ""
	if c.Behind != "" {
		behind = " It is connected via " + c.Behind + ", which is down, off or in maintenance."
	}
	end := at.Unix()
	if inc.Back > 0 {
		end = inc.Back
	}
	since := spanText(end - inc.Since)
	down := []string{"red_circle"}
	if c.Sev == sevEmergency {
		down = []string{"rotating_light"}
	}
	remind := fmt.Sprintf("For %s now (reminder %d of %d).", since, nth, max)
	if len(c.Affected) > 0 || (kind == "up" && inc.Told) {
		return c.groupText(kind, inc, remind, since, grp, down)
	}
	first := ""
	if len(c.Items) > 0 {
		first = c.Items[0].Name + " on " + c.Name
		if i := slices.IndexFunc(c.Items, func(it ntfItem) bool { return !inc.Old[it.ID] }); i > 0 {
			first = c.Items[i].Name + " on " + c.Name
		}
	}
	others := func(word string) string {
		if len(c.Items) < 2 {
			return ""
		}
		return ", and " + plural(len(c.Items)-1, "other "+word)
	}
	if c.Event == "ups" {
		return c.upsText(kind, inc, remind, since, grp, down)
	}
	if c.Event == "storage" || c.Event == "backup" {
		return c.healthText(kind, inc, remind, since, grp, down)
	}
	switch c.Event + "/" + kind {
	case "agent/down":
		return c.Name + ": agent disconnected", c.Why + behind + grp, down
	case "agent/remind":
		return c.Name + ": agent still disconnected", remind + behind + grp, []string{"repeat"}
	case "agent/up":
		return c.Name + ": agent reconnected", "It was disconnected for " + since + "." + grp, []string{"green_circle"}
	case "ping/down":
		return c.Name + ": ping timeout", c.Why + behind + grp, down
	case "ping/remind":
		return c.Name + ": still no ping answer", remind + behind + grp, []string{"repeat"}
	case "ping/up":
		return c.Name + " answers pings again", "It did not answer for " + since + "." + grp, []string{"green_circle"}

	case "service/down":
		return first + " is down" + others("service"), "Down: " + c.itemList() + "." + grp, down
	case "service/also":
		return fmt.Sprintf("%s: also %s down (%s down)", c.Name, newNames(c, inc), plural(len(c.Items), "service")), "Down: " + c.itemList() + "." + grp, down
	case "service/remind":
		return c.Name + ": " + plural(len(c.Items), "service") + " still down", remind + " Down: " + c.itemList() + "." + grp, []string{"repeat"}
	case "service/up":
		if len(inc.Seen) == 1 {
			for _, name := range inc.Seen {
				return name + " on " + c.Name + " works again", "It was down for " + since + "." + grp, []string{"green_circle"}
			}
		}
		return "All services on " + c.Name + " work again", "Services were down for " + since + "." + grp, []string{"green_circle"}

	case "resource/down":
		return first + " is over its limit" + others("check"), "Over the limit: " + c.itemList() + "." + grp, []string{"warning"}
	case "resource/also":
		return fmt.Sprintf("%s: also %s over the limit", c.Name, newNames(c, inc)), "Over the limit: " + c.itemList() + "." + grp, []string{"warning"}
	case "resource/remind":
		return c.Name + ": " + plural(len(c.Items), "disk or memory check") + " still over the limit", remind + " " + c.itemList() + "." + grp, []string{"repeat"}
	case "resource/up":
		return "Disk and memory on " + c.Name + " are within the limits again", "They were over the limit for " + since + "." + grp, []string{"green_circle"}

	case "updates/down":
		return c.Name + ": " + plural(c.Count, "update") + " available", plural(c.Count, "update") + " waiting to be installed." + grp, []string{"package"}
	case "updates/remind":
		return c.Name + ": " + plural(c.Count, "update") + " still waiting", remind + grp, []string{"repeat"}
	case "updates/up":
		return c.Name + ": all updates installed", "No updates are waiting anymore." + grp, []string{"white_check_mark"}
	case "security/down":
		return c.Name + ": " + plural(c.Count, "critical update") + " available", plural(c.Count, "security update") + " waiting to be installed." + grp, []string{"warning"}
	case "security/remind":
		return c.Name + ": " + plural(c.Count, "critical update") + " still waiting", remind + grp, []string{"repeat"}
	case "security/up":
		return c.Name + ": all critical updates installed", "No security updates are waiting anymore." + grp, []string{"white_check_mark"}
	case "reboot/down":
		return c.Name + " needs a reboot", strings.TrimSpace("Installed updates take effect after a reboot. "+c.Why) + grp, []string{"arrows_counterclockwise"}
	case "reboot/remind":
		return c.Name + ": reboot still required", remind + grp, []string{"repeat"}
	case "reboot/up":
		return c.Name + " has rebooted", "No reboot needed anymore." + grp, []string{"white_check_mark"}
	}
	return c.stateTitle(), c.Why + grp, down
}

func newNames(c *ntfCond, inc *ntfIncident) string {
	var names []string
	for _, it := range c.Items {
		if _, ok := inc.Seen[it.ID]; !ok {
			names = append(names, it.Name)
		}
	}
	return strings.Join(names, ", ") + map[bool]string{true: " is", false: " are"}[len(names) == 1]
}
