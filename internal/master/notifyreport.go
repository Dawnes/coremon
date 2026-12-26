package master

// The daily report: once a day, at the report time on the chosen days, one
// message per endpoint with what the "Add to daily report" rules take and
// is still open at that moment. What recovered before then is left out.

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const reportLate = 12 * time.Hour // a report missed longer ago (master off) is skipped

func (n *notifyState) dailyReport(cfg *NotifySettings, conds map[string]*ntfCond, at time.Time) {
	if !cfg.Report {
		n.f.Report = 0
		return
	}
	slot := cfg.reportSlot(at)
	if slot.IsZero() || slot.Unix() <= n.f.Report {
		return
	}
	first := n.f.Report == 0
	n.f.Report, n.dirty = slot.Unix(), true
	if first || at.Sub(slot) > reportLate {
		return
	}
	items, used := reportItems(cfg, conds)
	click := ""
	if !cfg.NoLink && cfg.PublicURL != "" {
		click = cfg.PublicURL + "/#/devices/cards"
	}
	for _, t := range cfg.Targets {
		if !t.On || (len(used) > 0 && !used[t.ID]) {
			continue
		}
		lines := items[t.ID]
		if len(lines) == 0 && cfg.RepSilent {
			continue
		}
		title, body := "Coremon daily report: nothing to report", "Nothing the daily report rules take is open."
		if len(lines) > 0 {
			title = fmt.Sprintf("Coremon daily report: %s", plural(len(lines), "item"))
			body = "• " + strings.Join(lines, "\n• ")
		}
		n.put(cfg, notifyMsg{Target: t.ID, Event: "report", Kind: "report", Sev: sevInfo, At: at.Unix(), Title: title, Body: body, Prio: 2, Tags: []string{"memo"}, Click: click}, at)
	}
}

func reportItems(cfg *NotifySettings, conds map[string]*ntfCond) (map[string][]string, map[string]bool) {
	used := map[string]bool{} // none: every endpoint that is on gets the report
	for _, r := range cfg.Rules {
		if r.On && r.Daily {
			for _, s := range r.Send {
				used[s.Target] = true
			}
		}
	}
	keys := make([]string, 0, len(conds))
	for k, c := range conds {
		if c.Down {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := conds[keys[i]], conds[keys[j]]
		if a.Name != b.Name {
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
		return keys[i] < keys[j]
	})
	out, told := map[string][]string{}, map[string]bool{}
	for _, k := range keys {
		c := conds[k]
		line, about := c, k
		if c.Held {
			if about = c.By; about == "" {
				continue // behind a device in maintenance
			}
			line = conds[about]
		}
		when := time.Unix(c.Since, 0)
		if c.Since == 0 {
			when = time.Now()
		}
		done := map[string]bool{}
		for _, r := range cfg.Rules {
			if ok, _ := r.matchWhy(c, when, cfg.loc()); !ok {
				continue
			}
			if r.Daily {
				for _, s := range r.Send {
					if !done[s.Target] && !told[s.Target+"|"+about] {
						done[s.Target], told[s.Target+"|"+about] = true, true
						out[s.Target] = append(out[s.Target], line.reportLine(cfg))
					}
				}
			}
			if r.Stop {
				break
			}
		}
	}
	return out, used
}

func (c *ntfCond) reportLine(cfg *NotifySettings) string {
	line := c.stateTitle()
	switch c.Event {
	case "agent", "ping":
		line = c.Name + ": " + eventPhrase(c.Event)
	case "service", "resource", "storage", "backup":
		var names []string
		for _, it := range c.Items {
			names = append(names, it.Name)
		}
		line += ": " + strings.Join(names, ", ")
	}
	if len(c.Affected) > 0 {
		line += ", " + plural(len(c.Affected), "device") + " affected"
	}
	if c.Since > 0 {
		line += " (since " + clockText(cfg, c.Since) + ")"
	}
	return line
}

func eventPhrase(key string) string {
	if d := notifyEventDefOf(key); d != nil {
		return strings.ToLower(d.Title[:1]) + d.Title[1:]
	}
	return key
}
