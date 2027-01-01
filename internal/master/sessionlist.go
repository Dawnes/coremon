package master

// Who is signed in: the list of sessions of a user, ending them, and ending
// one that leaves the trusted networks.

import (
	"net/http"
	"sort"
	"time"
)

type sessionView struct {
	ID      string `json:"id"`
	Start   int64  `json:"start"`
	IP      string `json:"ip"`
	Last    int64  `json:"last"`
	LastIP  string `json:"last_ip"`
	Current bool   `json:"current"`
}

// list returns the sessions of the user, the newest first.
func (s *sessions) list(userID, tok string) []sessionView {
	cur, now := sha256hex(tok), time.Now().Unix()
	out := []sessionView{}
	s.mu.Lock()
	for h, se := range s.m {
		if se.user == userID && now < se.start+s.life {
			out = append(out, sessionView{ID: se.id, Start: se.start, IP: se.ip, Last: se.last, LastIP: se.lastIP, Current: h == cur})
		}
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Current != out[j].Current {
			return out[i].Current
		}
		if out[i].Start != out[j].Start {
			return out[i].Start > out[j].Start
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// end ends one session of the user, or with an empty id all but keepTok.
func (s *sessions) end(userID, id, keepTok string) []session {
	keep := sha256hex(keepTok)
	var out []session
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, se := range s.m {
		if se.user == userID && (id == "" && h != keep || id != "" && se.id == id) {
			delete(s.m, h)
			out = append(out, se)
		}
	}
	return out
}

// sessionOf returns the user of a request and the seconds left. A session
// that was started in a trusted network ends when it is used from outside
// them, so a cookie stolen at home is of no use elsewhere.
func (s *Server) sessionOf(r *http.Request) (string, int64) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return "", 0
	}
	ip := clientIP(r)
	uid, left, start := s.sess.lookup(c.Value, ip)
	if uid == "" || start == ip {
		return uid, left
	}
	s.st.mu.Lock()
	set := s.st.st.Settings
	name := ""
	if u := s.st.userByID(uid); u != nil {
		name = u.Name
	}
	s.st.mu.Unlock()
	if !inTrustedNet(set, start) || inTrustedNet(set, ip) {
		return uid, left
	}
	s.sess.destroy(c.Value)
	s.audit.write(name, ip, "session.ended", name, "signed in from "+start+", a trusted network, then used from an untrusted one")
	return "", 0
}

func cookieToken(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) handleMySessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.sess.list(userFrom(r).ID, cookieToken(r)))
}

func (s *Server) handleEndMySession(w http.ResponseWriter, r *http.Request) {
	s.endSessions(w, r, userFrom(r).ID, userFrom(r).Name)
}

func (s *Server) handleUserSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.sess.list(r.PathValue("id"), cookieToken(r)))
}

func (s *Server) handleEndUserSession(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	u := s.st.userByID(r.PathValue("id"))
	name := ""
	if u != nil {
		name = u.Name
	}
	s.st.mu.Unlock()
	if u == nil {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	s.endSessions(w, r, r.PathValue("id"), name)
}

func (s *Server) endSessions(w http.ResponseWriter, r *http.Request, uid, name string) {
	var req struct {
		ID  string `json:"id"`
		All bool   `json:"all"`
	}
	if !readJSON(w, r, &req, 1024) {
		return
	}
	if req.All == (req.ID != "") {
		http.Error(w, "choose one session or all", http.StatusBadRequest)
		return
	}
	ended := s.sess.end(uid, req.ID, cookieToken(r))
	for _, se := range ended {
		s.audit.write(actor(r), clientIP(r), "session.ended", name, "signed out the session from "+se.ip)
	}
	writeJSON(w, map[string]int{"ended": len(ended)})
}
