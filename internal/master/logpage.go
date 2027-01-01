package master

// Pages, search and filters for the two logs under Activity: Notifications
// and Audit log. Newest first. "until" keeps the rows of a later page in
// place: what came after it is only counted.

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	logPageSize = 50
	maxLogQuery = 100
)

type logFilter struct {
	words        []string
	since, until int64
	page         int
}

func readLogFilter(q url.Values, now time.Time) logFilter {
	text := []rune(strings.ToLower(q.Get("q")))
	f := logFilter{words: strings.Fields(string(text[:min(len(text), maxLogQuery)]))}
	if days, _ := strconv.Atoi(q.Get("days")); days > 0 && days <= 3650 {
		f.since = now.Unix() - int64(days)*daySec
	}
	f.until, _ = strconv.ParseInt(q.Get("until"), 10, 64)
	f.page, _ = strconv.Atoi(q.Get("page"))
	return f
}

// has: every word is in one of the texts.
func (f *logFilter) has(texts ...string) bool {
	if len(f.words) == 0 {
		return true
	}
	all := strings.ToLower(strings.Join(texts, "\n"))
	return !slices.ContainsFunc(f.words, func(w string) bool { return !strings.Contains(all, w) })
}

type logPage[T any] struct {
	Entries []T   `json:"entries"`
	Page    int   `json:"page"`
	Pages   int   `json:"pages"`
	Size    int   `json:"size"`
	Total   int   `json:"total"` // that match, without the fresh ones
	Fresh   int   `json:"fresh"` // that match and came after "until"
	Any     bool  `json:"any"`   // the log has entries at all
	At      int64 `json:"at"`    // the newest entry: "until" for the next pages
}

// pageOf takes the entries newest first.
func pageOf[T any](f logFilter, all []T, at func(*T) int64, match func(*T) bool) logPage[T] {
	p := logPage[T]{Entries: []T{}, Size: logPageSize, Any: len(all) > 0}
	if len(all) > 0 {
		p.At = at(&all[0])
	}
	var hits []T
	for i := range all {
		e := &all[i]
		if at(e) < f.since || !match(e) {
			continue
		}
		if f.until > 0 && at(e) > f.until {
			p.Fresh++
			continue
		}
		hits = append(hits, *e)
	}
	p.Total = len(hits)
	p.Pages = max(1, (len(hits)+logPageSize-1)/logPageSize)
	p.Page = min(max(f.page, 1), p.Pages)
	from := (p.Page - 1) * logPageSize
	p.Entries = append(p.Entries, hits[from:min(from+logPageSize, len(hits))]...)
	return p
}

func (s *Server) deviceNames() map[string]string {
	names := map[string]string{}
	for _, a := range s.st.st.Agents {
		names[a.ID] = a.Name
	}
	for _, d := range s.st.st.Locals {
		names[d.ID] = d.Name
	}
	for _, v := range s.st.st.Virtuals {
		names[v.ID] = v.Name
	}
	return names
}

// ---- Activity → Notifications ----

func (s *Server) handleNotifyLog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.ntf.mu.Lock()
	all := slices.Clone(s.ntf.f.Log)
	waiting := len(s.ntf.f.Queue)
	s.ntf.mu.Unlock()
	slices.Reverse(all)
	is := func(key, v string) bool { return q.Get(key) == "" || q.Get(key) == v }
	f := readLogFilter(q, time.Now())
	p := pageOf(f, all, func(e *notifyLogEntry) int64 { return e.At }, func(e *notifyLogEntry) bool {
		return is("status", e.Status) && is("event", e.Event) && is("target", e.Target) && is("dev", e.Dev) && f.has(e.Title, e.Body, e.Rule, e.Error)
	})
	type endpoint struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	targets := []endpoint{}
	s.st.mu.Lock()
	on := s.st.st.Notify.anyOn()
	for _, t := range s.st.st.Notify.Targets {
		targets = append(targets, endpoint{t.ID, map[bool]string{true: t.Name, false: serviceName(t.Type)}[t.Type == notifyWebhook]})
	}
	devs := s.deviceNames()
	s.st.mu.Unlock()
	writeJSON(w, struct {
		logPage[notifyLogEntry]
		Waiting int               `json:"waiting"`
		On      bool              `json:"on"`
		Targets []endpoint        `json:"targets"`
		Names   map[string]string `json:"names"`
	}{p, waiting, on, targets, devs})
}

// ---- Activity → Audit log ----

var auditGroups = map[string]string{
	"session": "signin",
	"login":   "signin",
	"user":    "users", "account": "users", "password": "users",
	"agent": "devices", "device": "devices", "enroll": "devices", "token": "devices", "group": "devices",
	"network": "network",
	"cve":     "cves", "vulns": "cves", "osinfo": "cves",
	"backup":   "backups",
	"settings": "settings", "identity": "settings", "notify": "settings", "receiver": "settings",
	"master": "master", "releases": "master",
}

// auditGroup: what is not listed is an action of a module on a device, like
// updates.upgrade_all.
func auditGroup(action string) string {
	first, _, _ := strings.Cut(action, ".")
	if g := auditGroups[first]; g != "" {
		return g
	}
	return "jobs"
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	all := s.audit.read(q.Get("agent"), q.Get("user"))
	s.st.mu.Lock()
	retention := s.st.st.Settings.RetentionDays
	names := s.deviceNames()
	users := []string{}
	for _, u := range s.st.st.Users {
		users = append(users, u.Name)
	}
	s.st.mu.Unlock()
	slices.Sort(users)
	f, group := readLogFilter(q, time.Now()), q.Get("group")
	p := pageOf(f, all, func(e *auditEntry) int64 { return e.Time }, func(e *auditEntry) bool {
		return (group == "" || auditGroup(e.Action) == group) && f.has(e.Actor, e.Action, names[e.Agent], names[e.Target], e.Target, e.Detail, e.IP)
	})
	writeJSON(w, struct {
		logPage[auditEntry]
		Names     map[string]string `json:"names"`
		Users     []string          `json:"users"`
		Retention int               `json:"retention_days"`
	}{p, names, users, retention})
}
