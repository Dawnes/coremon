package master

// Port 8444 serves what devices use: the agent API, install commands and agent
// downloads, Passive Push and the Coremon Receiver. Port 8443 is the website.
//
// TRANSITION-8444: for now the website port still serves all of that too.
// Agents and Receivers that come in there are told the new port and move
// themselves; a device that cannot reach it shows "old port". Every piece of
// this transition carries the TRANSITION-8444 marker and goes when the
// website port stops serving devices.

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const defaultOutsidePort = "8444"

func (s *Server) outsideListen() string {
	if s.cfg.OutsideListen != "" {
		return s.cfg.OutsideListen
	}
	host, _, _ := net.SplitHostPort(s.cfg.Listen)
	return net.JoinHostPort(host, defaultOutsidePort)
}

func (s *Server) outsidePort() string {
	_, port, err := net.SplitHostPort(s.outsideListen())
	if err != nil || port == "" {
		return defaultOutsidePort
	}
	return port
}

func (s *Server) outsidePortNum() int {
	n, _ := strconv.Atoi(s.outsidePort())
	return n
}

func (s *Server) outsideRoutes(mux *http.ServeMux, old bool) {
	h := func(f http.HandlerFunc) http.HandlerFunc {
		if !old {
			return f
		}
		return func(w http.ResponseWriter, r *http.Request) { // TRANSITION-8444
			f(w, r.WithContext(context.WithValue(r.Context(), oldPortKey{}, true)))
		}
	}
	mux.HandleFunc("POST /api/agent/v5", h(s.handleSealed))
	mux.HandleFunc("GET /dl/core/{version}/{plat}", h(s.handlePublicCore))
	mux.HandleFunc("GET /install.sh", h(s.handleInstallScript))
	mux.HandleFunc("GET /dl/agent/{plat}", h(s.handlePublicAgent))
	for _, m := range []string{"GET", "POST"} {
		mux.HandleFunc(m+" /api/push/{secret}", h(s.handlePush(false)))
		mux.HandleFunc(m+" /api/push/{secret}/fail", h(s.handlePush(true)))
	}
	mux.HandleFunc("GET /api/receiver/hello", h(s.handleReceiverHello))
	mux.HandleFunc("POST /api/receiver/pair", h(s.handleReceiverPair))
	mux.HandleFunc("GET /api/receiver/poll", h(s.handleReceiverPoll))
	mux.HandleFunc("POST /api/receiver/unpair", h(s.handleReceiverUnpair))
	mux.HandleFunc("GET /api/receiver/update", h(s.handleReceiverUpdate))
}

func (s *Server) outsideHandler() http.Handler {
	mux := http.NewServeMux()
	s.outsideRoutes(mux, false)
	mux.HandleFunc("/", http.NotFound)
	return securityHeaders(mux)
}

// outsideBaseOf is the address devices use: the setting, else the host of the
// website address (or of this request) with port 8444. Callers hold st.mu or
// pass a copy of the settings.
func (s *Server) outsideBaseOf(set Settings, r *http.Request) string {
	if set.OutsideURL != "" {
		return strings.TrimRight(set.OutsideURL, "/")
	}
	host := ""
	if set.MasterURL != "" {
		if u, err := url.Parse(set.MasterURL); err == nil {
			host = safeHost(u.Host)
		}
	}
	if host == "" && r != nil {
		host = safeHost(r.Host)
	}
	if host == "" {
		return ""
	}
	return "https://" + net.JoinHostPort(host, s.outsidePort())
}

// ---- TRANSITION-8444: devices still on the website port ----

type oldPortKey struct{}

func onOldPort(r *http.Request) bool {
	v, _ := r.Context().Value(oldPortKey{}).(bool)
	return v
}
