package master

// Port 8444 serves what devices use: the agent API, install commands and agent
// downloads, Passive Push and the Coremon Receiver. Port 8443 is the website
// and serves none of these.

import (
	"net"
	"net/http"
	"net/url"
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

func (s *Server) outsideHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/agent/v5", s.handleSealed)
	mux.HandleFunc("GET /dl/core/{version}/{plat}", s.handlePublicCore)
	mux.HandleFunc("GET /install.sh", s.handleInstallScript)
	mux.HandleFunc("GET /dl/agent/{plat}", s.handlePublicAgent)
	for _, m := range []string{"GET", "POST"} {
		mux.HandleFunc(m+" /api/push/{secret}", s.handlePush(false))
		mux.HandleFunc(m+" /api/push/{secret}/fail", s.handlePush(true))
	}
	mux.HandleFunc("GET /api/receiver/hello", s.handleReceiverHello)
	mux.HandleFunc("POST /api/receiver/pair", s.handleReceiverPair)
	mux.HandleFunc("GET /api/receiver/poll", s.handleReceiverPoll)
	mux.HandleFunc("POST /api/receiver/unpair", s.handleReceiverUnpair)
	mux.HandleFunc("GET /api/receiver/update", s.handleReceiverUpdate)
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
