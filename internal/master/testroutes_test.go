package master

import (
	"net/http"
	"strings"
)

// testRoutes serves the website and the device paths (port 8444) on one test server.
func testRoutes(s *Server) http.Handler {
	web, dev := s.routes(), s.outsideHandler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		for _, pre := range []string{"/api/agent/", "/dl/", "/install.sh", "/api/push/", "/api/receiver/"} {
			if strings.HasPrefix(p, pre) {
				dev.ServeHTTP(w, r)
				return
			}
		}
		web.ServeHTTP(w, r)
	})
}
