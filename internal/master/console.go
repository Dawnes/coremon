package master

// Remote console: a popup on an agent device page where a user types command
// lines that run on the device (Settings → General → Remote commands). The
// master only passes them on, with the session's current directory: the
// agent decides what may run (its fixed list of forbidden commands, and the
// read-only list), and refuses everything in report-only mode. Nothing of it is stored: the lines and their output live
// in memory for a few minutes; the audit log records who opened a console on
// which device, not the commands.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"coremon/internal/proto"
)

const (
	consoleIdle      = 30 * 60 // a session without commands ends after 30 minutes
	consoleKeepRun   = 120     // a finished line is kept 2 minutes for the popup
	consolePickup    = 20      // the agent must pick a line up within 20 s
	consoleNoAnswer  = proto.ConsoleLimitSec + 15
	consoleMaxOutKep = proto.ConsoleMaxOutput + 4096
)

type consoleSession struct {
	ID      string
	AgentID string
	UserID  string
	Last    int64
	Run     string // the line running now
	Cwd     string // the current directory, as the agent last said ("" = its start)
}

type consoleRun struct {
	ID       string
	AgentID  string
	Session  string
	Created  int64
	Sent     int64 // picked up by the agent
	Out      strings.Builder
	Done     int64
	End      proto.ConsoleEnd
	Err      string
	StopSent bool
}

// consoleMode: what u may run in the console now ("" = no console).
func consoleMode(u *User, set Settings) string {
	switch {
	case u == nil || !set.RemoteCmds:
		return ""
	case u.Role == RoleAdmin:
		return proto.ConsoleFull
	case set.RemoteRO:
		return proto.ConsoleReadOnly
	}
	return ""
}

// consoleBlocked: why this device cannot run console lines now ("" = it can).
func (s *Server) consoleBlocked(a *Agent) string {
	switch {
	case a.Status == StatusPending || a.Removing:
		return "this device is not active"
	case s.belowMin(a):
		return "the agent of this device is older than the lowest allowed version"
	case a.Status == StatusReportOnly || a.ReportOnly:
		return "this device is in report-only mode: it refuses remote commands"
	case !s.online(a, time.Now().Unix()):
		return "the agent of this device is not connected"
	}
	return ""
}

// consoleTidy drops ended sessions and old lines. Caller holds s.st.mu.
func (s *Server) consoleTidy(now int64) {
	for id, c := range s.cons {
		if now-c.Last > consoleIdle {
			delete(s.cons, id)
		}
	}
	for id, r := range s.conRuns {
		if r.Done > 0 && now-r.Done > consoleKeepRun || now-r.Created > consoleIdle {
			delete(s.conRuns, id)
		}
	}
}

// consoleSessionOf: the caller's own session on this device.
func (s *Server) consoleSessionOf(w http.ResponseWriter, r *http.Request, sid string) *consoleSession {
	c := s.cons[sid]
	if c == nil || c.AgentID != r.PathValue("id") || c.UserID != userFrom(r).ID {
		http.Error(w, "this console session has ended", http.StatusGone)
		return nil
	}
	return c
}

// handleConsoleOpen: POST /api/ui/agents/{id}/console/open.
func (s *Server) handleConsoleOpen(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	now := time.Now().Unix()
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	mode := consoleMode(u, s.st.st.Settings)
	if mode == "" {
		http.Error(w, "remote commands are not allowed for you (Settings → General → Remote commands)", http.StatusForbidden)
		return
	}
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	if why := s.consoleBlocked(a); why != "" {
		http.Error(w, why, http.StatusConflict)
		return
	}
	s.consoleTidy(now)
	if s.cons == nil {
		s.cons = map[string]*consoleSession{}
	}
	if s.conRuns == nil {
		s.conRuns = map[string]*consoleRun{}
	}
	c := &consoleSession{ID: "cs_" + randHex(8), AgentID: a.ID, UserID: u.ID, Last: now}
	s.cons[c.ID] = c
	what := map[string]string{proto.ConsoleFull: "administrator", proto.ConsoleReadOnly: "read-only commands"}[mode]
	s.audit.writeAgent(actor(r), clientIP(r), "agent.console", a, "console opened ("+what+")")
	writeJSON(w, map[string]any{"session": c.ID})
}

// handleConsoleRun: POST /api/ui/agents/{id}/console/run {session, line}:
// sends one line to the agent; the popup follows it with handleConsoleOut.
func (s *Server) handleConsoleRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Session string `json:"session"`
		Line    string `json:"line"`
	}
	if !readJSON(w, r, &req, 8192) {
		return
	}
	line := strings.TrimSpace(req.Line)
	now := time.Now().Unix()
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	c := s.consoleSessionOf(w, r, req.Session)
	if c == nil {
		return
	}
	a := s.st.st.Agents[c.AgentID]
	mode := consoleMode(userFrom(r), s.st.st.Settings)
	if a == nil || mode == "" {
		delete(s.cons, c.ID)
		http.Error(w, "this console session has ended", http.StatusGone)
		return
	}
	c.Last = now
	if line == "" || len(line) > proto.ConsoleMaxLine || strings.IndexFunc(line, unicode.IsControl) >= 0 {
		writeJSON(w, map[string]any{"denied": true})
		return
	}
	if c.Run != "" {
		if old := s.conRuns[c.Run]; old != nil && old.Done == 0 {
			http.Error(w, "a command is still running", http.StatusConflict)
			return
		}
	}
	if why := s.consoleBlocked(a); why != "" {
		http.Error(w, why, http.StatusConflict)
		return
	}
	run := &consoleRun{ID: "c_" + randHex(8), AgentID: a.ID, Session: c.ID, Created: now}
	s.conRuns[run.ID] = run
	c.Run = run.ID
	params, _ := json.Marshal(proto.ConsoleParams{Line: line, Mode: mode, Cwd: c.Cwd})
	s.consoleSend(a.ID, proto.Command{ID: run.ID, Type: proto.CmdConsole, Params: params, Timeout: consoleNoAnswer})
	writeJSON(w, map[string]any{"run": run.ID})
}

// consoleSend queues a command for the agent's next poll. Caller holds s.st.mu.
func (s *Server) consoleSend(agentID string, cmd proto.Command) {
	if s.conQueue == nil {
		s.conQueue = map[string][]proto.Command{}
	}
	s.conQueue[agentID] = append(s.conQueue[agentID], cmd)
	s.wake(agentID)
}

// consoleTake: the console commands waiting for this agent. Caller holds s.st.mu.
func (s *Server) consoleTake(a *Agent, now int64) []proto.Command {
	q := s.conQueue[a.ID]
	if len(q) == 0 {
		return nil
	}
	delete(s.conQueue, a.ID)
	why := s.consoleBlocked(a) // turned report-only or too old meanwhile
	for _, c := range q {
		if r := s.conRuns[c.ID]; r != nil {
			r.Sent = now
			if why != "" {
				r.Done, r.End.Code, r.Err = now, -1, why
			}
		}
	}
	if why != "" {
		return nil
	}
	return q
}

// consoleOutput: output of a line from the agent. Caller holds s.st.mu.
func (s *Server) consoleOutput(agentID, id, data string) bool {
	r := s.conRuns[id]
	if r == nil {
		return false
	}
	if r.AgentID == agentID && r.Done == 0 && r.Out.Len() < consoleMaxOutKep {
		r.Out.WriteString(clip(cleanLog(data), consoleMaxOutKep-r.Out.Len()))
	}
	return true
}

// consoleResult: how a line ended. Caller holds s.st.mu.
func (s *Server) consoleResult(agentID string, res proto.Result) bool {
	r := s.conRuns[res.CommandID]
	if r == nil {
		return false
	}
	if r.AgentID != agentID || r.Done > 0 {
		return true
	}
	r.Done = time.Now().Unix()
	if !res.OK {
		r.Err = clip(cleanLog(res.Error), 300)
	} else if json.Unmarshal(res.Data, &r.End) != nil {
		r.Err = "the agent sent no readable answer"
	}
	if c := s.cons[r.Session]; c != nil && r.End.Cwd != "" {
		c.Cwd = r.End.Cwd
	}
	return true
}

// handleConsoleOut: GET /api/ui/agents/{id}/console/run/{run}?from=N: the
// output from byte N on, and how the line ended once it has.
func (s *Server) handleConsoleOut(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	now := time.Now().Unix()
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	run := s.conRuns[r.PathValue("run")]
	if run == nil || s.consoleSessionOf(w, r, run.Session) == nil {
		if run == nil {
			http.Error(w, "this command has ended", http.StatusGone)
		}
		return
	}
	// The agent never took it, or never answered: end it here.
	if run.Done == 0 && (run.Sent == 0 && now-run.Created > consolePickup || run.Sent > 0 && now-run.Sent > consoleNoAnswer) {
		run.Done, run.End.Code = now, -1
		run.Err = "the device did not answer"
	}
	out := run.Out.String()
	from = min(max(from, 0), len(out))
	res := map[string]any{"out": out[from:], "next": len(out), "done": run.Done > 0}
	if run.Done > 0 {
		res["code"], res["denied"], res["timeout"], res["stopped"], res["clipped"] = run.End.Code, run.End.Denied, run.End.Timeout, run.End.Stopped, run.End.Clipped
		if run.Err != "" {
			res["error"] = run.Err
		}
		if c := s.cons[run.Session]; c != nil && c.Cwd != "" {
			res["cwd"] = c.Cwd
		}
	}
	writeJSON(w, res)
}

// handleConsoleStop: POST /api/ui/agents/{id}/console/stop {session}: ends
// the running line early.
func (s *Server) handleConsoleStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Session string `json:"session"`
	}
	if !readJSON(w, r, &req, 1024) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	c := s.consoleSessionOf(w, r, req.Session)
	if c == nil {
		return
	}
	s.consoleStop(c)
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) consoleStop(c *consoleSession) {
	run := s.conRuns[c.Run]
	if run == nil || run.Done > 0 || run.StopSent {
		return
	}
	run.StopSent = true
	if run.Sent == 0 {
		// Not picked up yet: take it back.
		q := s.conQueue[c.AgentID]
		for i, cmd := range q {
			if cmd.ID == run.ID {
				s.conQueue[c.AgentID] = append(q[:i:i], q[i+1:]...)
				break
			}
		}
		run.Done, run.End = time.Now().Unix(), proto.ConsoleEnd{Code: -1, Stopped: true}
		return
	}
	params, _ := json.Marshal(proto.ConsoleStopParams{Run: run.ID})
	s.consoleSend(c.AgentID, proto.Command{ID: "c_" + randHex(8), Type: proto.CmdConsoleStop, Params: params, Timeout: 10})
}

// handleConsoleClose: POST /api/ui/agents/{id}/console/close {session}: the
// popup was closed (or "exit"): a running line is stopped.
func (s *Server) handleConsoleClose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Session string `json:"session"`
	}
	if !readJSON(w, r, &req, 1024) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if c := s.cons[req.Session]; c != nil && c.UserID == userFrom(r).ID {
		s.consoleStop(c)
		delete(s.cons, c.ID)
	}
	writeJSON(w, map[string]bool{"ok": true})
}
