package master

// Network dependencies ("Connected via"): a device that fails while a device
// above it is down or in maintenance is shown as unreachable behind it
// instead of down. Its checks keep running, so it recovers at once.

import (
	"fmt"
	"strings"
	"time"
)

type devRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Server) viaOf(id string) string {
	if d := s.st.st.Locals[id]; d != nil {
		return d.Via
	}
	if a := s.st.st.Agents[id]; a != nil {
		return a.Via
	}
	if v := s.st.st.Virtuals[id]; v != nil {
		return v.Via
	}
	return ""
}

func (s *Server) devRefOf(id string) *devRef {
	if d := s.st.st.Locals[id]; d != nil {
		return &devRef{ID: d.ID, Name: d.Name}
	}
	if a := s.st.st.Agents[id]; a != nil && a.Status != StatusPending {
		return &devRef{ID: a.ID, Name: a.Name}
	}
	if v := s.st.st.Virtuals[id]; v != nil {
		return &devRef{ID: v.ID, Name: v.Name}
	}
	return nil
}

func (s *Server) checkVia(id, via string) (string, error) {
	via = strings.TrimSpace(via)
	if via == "" {
		return "", nil
	}
	if via == id {
		return "", fmt.Errorf("a device cannot be connected via itself")
	}
	p := s.devRefOf(via)
	if p == nil {
		return "", fmt.Errorf("the device to connect via was not found")
	}
	seen := map[string]bool{}
	for x := s.viaOf(via); x != "" && !seen[x]; x = s.viaOf(x) {
		seen[x] = true
		if x == id {
			return "", fmt.Errorf("%s is connected via this device: choose a device above it, not below it", p.Name)
		}
	}
	return via, nil
}

func (s *Server) viaName(id string) string {
	if id == "" {
		return "none"
	}
	if p := s.devRefOf(id); p != nil {
		return p.Name
	}
	return id
}

func (s *Server) viaChain(id string) []devRef {
	var out []devRef
	seen := map[string]bool{id: true}
	for x := s.viaOf(id); x != "" && !seen[x]; x = s.viaOf(x) {
		seen[x] = true
		p := s.devRefOf(x)
		if p == nil {
			break
		}
		out = append(out, *p)
	}
	return out
}

func (s *Server) dropVia(id string) {
	s.dropTips(id)
	s.dropSNMP(id)
	for _, d := range s.st.st.Locals {
		if d.Via == id {
			d.Via, d.ViaPort = "", ""
		}
	}
	for _, a := range s.st.st.Agents {
		if a.Via == id {
			a.Via, a.ViaPort = "", ""
		}
	}
	for _, v := range s.st.st.Virtuals {
		if v.Via == id {
			v.Via, v.ViaPort = "", ""
		}
	}
}

func (s *Server) failing(id string, now int64) bool {
	if d := s.st.st.Locals[id]; d != nil {
		if d.Maint != nil {
			return false
		}
		lv := s.checksView(&d.Checks, false, false)
		return lv.Checked && !lv.Up
	}
	if a := s.st.st.Agents[id]; a != nil {
		return a.Maint == nil && a.Status != StatusPending && !s.online(a, now)
	}
	return false
}

func (s *Server) inMaint(id string) bool {
	if d := s.st.st.Locals[id]; d != nil {
		return d.Maint != nil
	}
	if a := s.st.st.Agents[id]; a != nil {
		return a.Maint != nil
	}
	return false
}

func (s *Server) blockedBy(id string, now int64) *devRef {
	var cause string
	seen := map[string]bool{id: true}
	for x := s.viaOf(id); x != "" && !seen[x]; x = s.viaOf(x) {
		seen[x] = true
		if v := s.st.st.Virtuals[x]; v != nil {
			if v.Special != "" {
				break
			}
			continue
		}
		if !s.inMaint(x) && !s.failing(x, now) {
			break
		}
		cause = x
	}
	if cause == "" {
		return nil
	}
	return s.devRefOf(cause)
}

func (s *Server) unreachable(id string, down bool) *devRef {
	if !down {
		return nil
	}
	return s.blockedBy(id, time.Now().Unix())
}

func (s *Server) noteBehind(id string, failed bool, hist []histSlot, now time.Time) {
	if !failed || len(hist) == 0 || s.blockedBy(id, now.Unix()) == nil {
		return
	}
	hist[len(hist)-1].U++
}
