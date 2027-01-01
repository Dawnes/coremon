package master

// Website users, roles and sign-in.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var userNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)

type perm int

const (
	permView perm = iota
	permChange
)

var rolePerms = map[string]map[perm]bool{
	RoleAdmin:  {permView: true, permChange: true},
	RoleViewer: {permView: true},
}

func can(u *User, p perm) bool { return u != nil && rolePerms[u.Role][p] }

type ctxKey struct{}

func userFrom(r *http.Request) *User {
	u, _ := r.Context().Value(ctxKey{}).(*User)
	return u
}

func actor(r *http.Request) string {
	if u := userFrom(r); u != nil {
		return u.Name
	}
	return "?"
}

func (s *Server) requireUI(p perm, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Coremon") != "1" {
			http.Error(w, "missing X-Coremon header", http.StatusForbidden)
			return
		}
		uid, left := s.sessionOf(r)
		sessionLeft(w, left)
		s.st.mu.Lock()
		u := s.st.userByID(uid)
		var uc User
		if u != nil {
			uc = *u
		}
		s.st.mu.Unlock()
		if u == nil || uc.Locked {
			http.Error(w, "not logged in", http.StatusUnauthorized)
			return
		}
		if uc.MustChange && r.URL.Path != "/api/ui/password" {
			http.Error(w, "password change required", http.StatusForbidden)
			return
		}
		if !can(&uc, p) {
			http.Error(w, "your account is read-only", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet {
			defer s.ov.drop() // the next overview shows the change at once
		}
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &uc)))
	}
}

// sessionLeft tells the page in how many seconds this session ends.
func sessionLeft(w http.ResponseWriter, left int64) {
	w.Header().Set("X-Session-Left", strconv.FormatInt(left, 10))
}

type userView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Created    int64  `json:"created"`
	Permanent  bool   `json:"permanent"`
	MustChange bool   `json:"must_change"`
	Locked     bool   `json:"locked"`
	TwoFA      bool   `json:"two_fa"`
	TwoFASince int64  `json:"two_fa_since,omitempty"`
	LastLogin  int64  `json:"last_login,omitempty"`
	LastIP     string `json:"last_ip,omitempty"`
	Sessions   int    `json:"sessions"`
}

func viewUser(u *User) userView {
	return userView{ID: u.ID, Name: u.Name, Role: u.Role, Created: u.Created, Permanent: u.Name == adminName, MustChange: u.MustChange, Locked: u.Locked,
		TwoFA: u.TOTPSecret != "", TwoFASince: u.TOTPSince, LastLogin: u.LastLogin, LastIP: u.LastIP}
}

func (s *Server) setCookie(w http.ResponseWriter, tok string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"authenticated": false, "min_password": minPasswordLen, "max_password": maxPasswordLen}

	_, statErr := os.Stat(s.initialPwPath())
	s.st.mu.Lock()
	out["initial_setup"] = statErr == nil && s.st.userByID(s.st.st.InitialUser) != nil
	// For the "LOCAL TIME" clock on the sign-in page: only the current offset
	// from UTC in seconds, not the name of the time zone.
	_, off := time.Now().In(s.zone()).Zone()
	out["utc_offset"] = off
	s.st.mu.Unlock()
	if uid, left := s.sessionOf(r); uid != "" {
		sessionLeft(w, left)
		s.st.mu.Lock()
		if u := s.st.userByID(uid); u != nil {
			_, statErr := os.Stat(s.initialPwPath())
			out["authenticated"] = true
			out["version"], out["build_date"] = s.cfg.Version, s.cfg.BuildDate
			out["user"] = viewUser(u)
			out["can_change"] = can(u, permChange)
			out["initial_password"] = statErr == nil && u.ID == s.st.st.InitialUser
			out["must_change"] = u.MustChange
			if !u.Locked {
				out["app"] = s.appName()
			}
			out["prev_login"], out["prev_ip"] = u.PrevLogin, u.PrevIP
			out["notify_email"] = u.NotifyEmail
			out["folds"] = s.userFolds(u)
			out["time_zone"] = s.st.st.Settings.TimeZone
			out["devices_home"] = devicesHome(s.st.st.Settings.DevicesHome)
		}
		s.st.mu.Unlock()
	}
	writeJSON(w, out)
}

// hashTurn waits for one of the few places to check a password; the caller
// gives it back.
func (s *Server) hashTurn(w http.ResponseWriter, r *http.Request) bool {
	select {
	case s.hashSem <- struct{}{}:
		return true
	case <-time.After(5 * time.Second):
		w.Header().Set("Retry-After", "5")
		http.Error(w, "busy, try again", http.StatusServiceUnavailable)
	case <-r.Context().Done():
	}
	return false
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Coremon") != "1" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ip := clientIP(r)
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !s.readForm(w, r, &req) {
		return
	}

	name := strings.ToLower(strings.TrimSpace(req.Username))
	if len(name) > 32 {
		name = name[:32]
	}
	key := name
	s.st.mu.Lock()
	nearby := trustedIP(s.st.st.Settings, ip)
	s.st.mu.Unlock()

	// Counted before the password check, so parallel attempts cannot bypass the limits.
	if !s.sess.reserveLogin(ip) {
		http.Error(w, tooManyText, http.StatusTooManyRequests)
		return
	}
	ok, prev := s.sess.reserveAccount(key, nearby, time.Now())
	if !ok {
		s.sess.forgiveLogin(ip)
		http.Error(w, tooManyText, http.StatusTooManyRequests)
		return
	}
	forgive := func() {
		s.sess.forgiveLogin(ip)
		s.sess.forgiveAccount(key, prev)
	}

	if !s.hashTurn(w, r) {
		forgive()
		return
	}
	defer func() { <-s.hashSem }()
	s.st.mu.Lock()
	u := s.st.userByName(name)
	hash, uid, locked := dummyHash, "", false
	if u != nil {
		hash, uid, name, locked = u.PasswordHash, u.ID, u.Name, u.Locked
	}
	s.st.mu.Unlock()
	if !checkPassword(hash, req.Password) || uid == "" {
		s.audit.write(cleanText(name, 32), ip, "login.failed", "", "")
		if n := prev.n + 1; n >= acctFreeTries {
			s.audit.write(cleanText(name, 32), ip, "login.backoff", "", fmt.Sprintf("%d failed sign-ins: must wait %s", n, pushDur(int64(acctWaitFor(n, nearby)/time.Second))))
		}
		time.Sleep(400 * time.Millisecond)
		http.Error(w, "wrong user name or password", http.StatusUnauthorized)
		return
	}

	s.sess.clearAccount(key)
	// Only told with the right password: reveals nothing about accounts.
	if locked {
		s.audit.write(name, ip, "login.locked", "", "account is locked")
		time.Sleep(400 * time.Millisecond)
		http.Error(w, "Your account is locked", http.StatusForbidden)
		return
	}
	s.st.mu.Lock()
	twoFA := u.TOTPSecret != ""
	trusted := twoFA && trustedIP(s.st.st.Settings, ip)
	refuse := !twoFA && s.st.st.Settings.TFARequired && !inTrustedNet(s.st.st.Settings, ip)
	s.st.mu.Unlock()
	if refuse {
		s.audit.write(name, ip, "login.refused", "", "no 2FA, from an untrusted network")
		time.Sleep(400 * time.Millisecond)
		http.Error(w, "Sign-in is not allowed from this network", http.StatusForbidden)
		return
	}
	s.sess.forgiveLogin(ip)
	if twoFA && !trusted {
		writeJSON(w, map[string]any{"code_required": true, "ticket": s.tfa.newTicket(uid, ip, time.Now())})
		return
	}
	s.setCookie(w, s.sess.create(uid, ip))
	s.signedInNow(uid, ip)
	detail := ""
	if trusted {
		detail = "2FA skipped: trusted network"
	}
	s.audit.write(name, ip, "login", "", detail)
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.sess.destroy(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !s.readForm(w, r, &req) {
		return
	}
	if msg := passwordProblem(req.New); msg != "" {
		http.Error(w, "new "+msg, http.StatusBadRequest)
		return
	}
	me, ip := userFrom(r), clientIP(r)
	s.st.mu.Lock()
	nearby := trustedIP(s.st.st.Settings, ip)
	s.st.mu.Unlock()
	key := wrongPwKey(me.Name)
	ok, prev := s.sess.reserveAccount(key, nearby, time.Now())
	if !ok {
		http.Error(w, tooManyText, http.StatusTooManyRequests)
		return
	}
	if !s.hashTurn(w, r) {
		s.sess.forgiveAccount(key, prev)
		return
	}
	defer func() { <-s.hashSem }()
	if !checkPassword(me.PasswordHash, req.Current) {
		s.audit.write(me.Name, ip, "password.wrong", me.Name, "wrong current password")
		if n := prev.n + 1; n >= acctFreeTries {
			s.audit.write(me.Name, ip, "password.backoff", me.Name, fmt.Sprintf("%d wrong current passwords: must wait %s", n, pushDur(int64(acctWaitFor(n, nearby)/time.Second))))
		}
		time.Sleep(400 * time.Millisecond)
		http.Error(w, "current password is wrong", http.StatusForbidden)
		return
	}
	s.sess.clearAccount(key)
	if me.MustChange && req.New == req.Current {
		http.Error(w, "choose a new password, not the generated one", http.StatusBadRequest)
		return
	}
	h := hashPassword(req.New)
	s.st.mu.Lock()
	u := s.st.userByID(me.ID)
	if u == nil || u.PasswordHash != me.PasswordHash {
		s.st.mu.Unlock()
		http.Error(w, "your password was changed elsewhere; sign in again", http.StatusConflict)
		return
	}
	u.PasswordHash, u.MustChange = h, false
	if u.ID == s.st.st.InitialUser {
		os.Remove(s.initialPwPath())
	}
	s.st.markDirty()
	s.st.mu.Unlock()
	s.setCookie(w, s.sess.replaceAll(u.ID, cookieToken(r), ip))
	s.audit.write(me.Name, clientIP(r), "password.changed", me.Name, "")
	writeJSON(w, map[string]bool{"ok": true})
}

const maxEmailLen = 254

var emailRe = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*\.[A-Za-z]{2,63}$`)

var foldPages = []string{"cards", "list"}

func (s *Server) foldGroups() map[string]bool {
	known := map[string]bool{"": true}
	for _, g := range s.st.st.Groups {
		known[g.ID] = true
	}
	return known
}

func (s *Server) userFolds(u *User) map[string][]string {
	known := s.foldGroups()
	out := map[string][]string{}
	for _, p := range foldPages {
		l := []string{}
		for _, id := range u.Folds[p] {
			if known[id] {
				l = append(l, id)
			}
		}
		out[p] = l
	}
	return out
}

func (s *Server) handleFolds(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Page   string   `json:"page"`
		Folded []string `json:"folded"`
	}
	if !readJSON(w, r, &req, 16<<10) {
		return
	}
	if !slices.Contains(foldPages, req.Page) {
		http.Error(w, "unknown page", http.StatusBadRequest)
		return
	}
	me := userFrom(r)
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	u := s.st.userByID(me.ID)
	if u == nil {
		http.Error(w, "unknown user", http.StatusNotFound)
		return
	}
	known := s.foldGroups()
	l := []string{}
	for _, id := range req.Folded {
		if known[id] && !slices.Contains(l, id) {
			l = append(l, id)
		}
	}
	if u.Folds == nil {
		u.Folds = map[string][]string{}
	}
	u.Folds[req.Page] = l
	s.st.markDirty()
	writeJSON(w, s.userFolds(u))
}

func (s *Server) handleNotifyEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !readJSON(w, r, &req, 1024) {
		return
	}
	email := strings.TrimSpace(req.Email)
	if email != "" && (len(email) > maxEmailLen || !emailRe.MatchString(email)) {
		http.Error(w, "that is not a valid email address", http.StatusBadRequest)
		return
	}
	me := userFrom(r)
	s.st.mu.Lock()
	u := s.st.userByID(me.ID)
	if u == nil {
		s.st.mu.Unlock()
		http.Error(w, "unknown user", http.StatusNotFound)
		return
	}
	old := u.NotifyEmail
	u.NotifyEmail = email
	s.st.markDirty()
	s.st.mu.Unlock()
	switch {
	case old == email:
	case email == "":
		s.audit.write(me.Name, clientIP(r), "account.email_removed", me.Name, "notification email removed")
	default:
		s.audit.write(me.Name, clientIP(r), "account.email_changed", me.Name, "notification email changed")
	}
	writeJSON(w, map[string]string{"email": email})
}

func passwordProblem(pw string) string {
	if n := utf8.RuneCountInString(pw); n < minPasswordLen || n > maxPasswordLen || !utf8.ValidString(pw) {
		return fmt.Sprintf("password must be %d-%d characters", minPasswordLen, maxPasswordLen)
	}
	return ""
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	out := []userView{}
	for _, u := range s.st.st.Users {
		v := viewUser(u)
		v.Sessions = len(s.sess.list(u.ID, ""))
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, out)
}

func validRole(r string) bool { _, ok := rolePerms[r]; return ok }

func (s *Server) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if !s.readForm(w, r, &req) {
		return
	}
	name := strings.ToLower(strings.TrimSpace(req.Name))
	switch {
	case !userNameRe.MatchString(name):
		http.Error(w, "user name: 1-32 characters, lowercase letters, digits, . _ -", http.StatusBadRequest)
		return
	case !validRole(req.Role):
		http.Error(w, "invalid role", http.StatusBadRequest)
		return
	case passwordProblem(req.Password) != "":
		http.Error(w, passwordProblem(req.Password), http.StatusBadRequest)
		return
	}
	h := hashPassword(req.Password)
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if s.st.userByName(name) != nil {
		http.Error(w, "a user with this name exists", http.StatusConflict)
		return
	}
	u := &User{ID: "u_" + randHex(6), Name: name, Role: req.Role, PasswordHash: h, Created: time.Now().Unix()}
	s.st.st.Users = append(s.st.st.Users, u)
	s.st.markDirty()
	s.audit.write(actor(r), clientIP(r), "user.created", name, "role "+req.Role)
	writeJSON(w, viewUser(u))
}

func (s *Server) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Role     *string `json:"role"`
		Password *string `json:"password"`
		Locked   *bool   `json:"locked"`
		TwoFA    *bool   `json:"two_fa"`
	}
	if !s.readForm(w, r, &req) {
		return
	}
	if req.Locked != nil && (req.Role != nil || req.Password != nil) {
		http.Error(w, "lock or unlock on its own", http.StatusBadRequest)
		return
	}
	if req.TwoFA != nil {
		s.adminTurnOff2FA(w, r, *req.TwoFA)
		return
	}
	if req.Password != nil && passwordProblem(*req.Password) != "" {
		http.Error(w, passwordProblem(*req.Password), http.StatusBadRequest)
		return
	}
	if req.Password != nil && r.PathValue("id") == userFrom(r).ID {
		http.Error(w, "change your own password in My Account", http.StatusConflict)
		return
	}
	var h string
	if req.Password != nil {
		h = hashPassword(*req.Password)
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	u := s.st.userByID(r.PathValue("id"))
	if u == nil {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	signOut := false
	if req.Locked != nil && *req.Locked != u.Locked {
		if u.ID == userFrom(r).ID {
			http.Error(w, "you cannot lock your own account", http.StatusConflict)
			return
		}
		// At least one administrator must always be able to sign in.
		if *req.Locked && s.st.lastActiveAdmin(u) {
			http.Error(w, "this is the last administrator who can sign in; it cannot be locked", http.StatusConflict)
			return
		}
		u.Locked = *req.Locked
		if u.Locked {
			s.audit.write(actor(r), clientIP(r), "user.locked", u.Name, "")
			signOut = true
		} else {
			s.audit.write(actor(r), clientIP(r), "user.unlocked", u.Name, "")
		}
	}
	if req.Role != nil && *req.Role != u.Role {
		if !validRole(*req.Role) {
			http.Error(w, "invalid role", http.StatusBadRequest)
			return
		}
		if u.Name == adminName {
			http.Error(w, "the admin account is permanent and stays administrator", http.StatusConflict)
			return
		}
		if s.st.lastActiveAdmin(u) {
			http.Error(w, "this is the last administrator who can sign in; make someone else administrator (or unlock one) first", http.StatusConflict)
			return
		}
		s.audit.write(actor(r), clientIP(r), "user.role", u.Name, u.Role+" → "+*req.Role)
		u.Role, signOut = *req.Role, true
	}
	if req.Password != nil {
		u.PasswordHash, u.MustChange = h, false
		if u.ID == s.st.st.InitialUser {
			os.Remove(s.initialPwPath())
		}
		s.sess.clearAccount(wrongPwKey(u.Name))
		s.audit.write(actor(r), clientIP(r), "user.password_reset", u.Name, "")
		signOut = true
	}
	s.st.markDirty()
	if signOut && u.ID != userFrom(r).ID {
		s.sess.destroyUser(u.ID)
	}
	writeJSON(w, viewUser(u))
}

func (s *Server) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	u := s.st.userByID(r.PathValue("id"))
	if u == nil {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	if u.ID == userFrom(r).ID {
		http.Error(w, "you cannot remove your own account", http.StatusConflict)
		return
	}
	if u.Name == adminName {
		http.Error(w, "the admin account is permanent and cannot be removed", http.StatusConflict)
		return
	}
	if s.st.lastActiveAdmin(u) {
		http.Error(w, "this is the last administrator who can sign in", http.StatusConflict)
		return
	}
	keep := s.st.st.Users[:0]
	for _, x := range s.st.st.Users {
		if x.ID != u.ID {
			keep = append(keep, x)
		}
	}
	s.st.st.Users = keep
	s.st.markDirty()
	s.sess.destroyUser(u.ID)
	s.audit.write(actor(r), clientIP(r), "user.removed", u.Name, "")
	writeJSON(w, map[string]bool{"ok": true})
}
