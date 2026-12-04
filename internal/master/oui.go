package master

// The makers of network cards (IEEE "MA-L" assignments), for the vendor
// column of the network scan. The list is downloaded from the IEEE once a
// week while the scan is on (Settings → General → Lookups can switch it
// off) and kept as oui.txt; it is not part of the source code.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	ouiURL      = "https://standards-oui.ieee.org/oui/oui.csv"
	ouiEvery    = 7 * 24 * time.Hour
	ouiRetry    = 6 * time.Hour
	maxOUIBytes = 16 << 20
)

func (s *Server) ouiPath() string { return filepath.Join(s.cfg.DataDir, "oui.txt") }

func (s *Server) ouiSource() string {
	if s.cfg.OUIURL != "" {
		return s.cfg.OUIURL
	}
	return ouiURL
}

// loadOUI reads oui.txt: one "AABBCC<tab>maker" per line.
func (s *Server) loadOUI() {
	b, err := os.ReadFile(s.ouiPath())
	if err != nil {
		return
	}
	m := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "\t"); ok && len(k) == 6 {
			m[k] = v
		}
	}
	s.net.mu.Lock()
	s.net.oui = m
	s.net.mu.Unlock()
}

// parseOUI reads the IEEE CSV (Registry, Assignment, Organization Name, …).
func parseOUI(b []byte) (map[string]string, error) {
	r := csv.NewReader(bytes.NewReader(b))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	m := map[string]string{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(rec) < 3 || rec[0] != "MA-L" || len(rec[1]) != 6 {
			continue
		}
		if name := cleanText(strings.TrimSpace(rec[2]), 80); name != "" {
			m[strings.ToUpper(rec[1])] = name
		}
	}
	if len(m) < 1000 {
		return nil, fmt.Errorf("only %d entries: not the expected list", len(m))
	}
	return m, nil
}

// ouiVendor: the maker of a MAC address, "private address" for a randomised
// one, "" when unknown.
func (s *Server) ouiVendor(mac string) string {
	hw, err := net.ParseMAC(mac)
	if err != nil || len(hw) < 3 {
		return ""
	}
	if hw[0]&0x02 != 0 {
		return "private address"
	}
	s.net.mu.Lock()
	defer s.net.mu.Unlock()
	return s.net.oui[fmt.Sprintf("%02X%02X%02X", hw[0], hw[1], hw[2])]
}

func (s *Server) ouiLoop(stop <-chan struct{}) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		s.st.mu.Lock()
		want := s.st.st.NetScan.On && !s.st.st.Settings.OUIOff
		s.st.mu.Unlock()
		s.net.mu.Lock()
		f := s.net.f
		s.net.mu.Unlock()
		now := time.Now()
		due := now.Sub(time.Unix(f.OUIAt, 0)) >= ouiEvery && (f.OUIErr == "" || now.Sub(time.Unix(f.OUITry, 0)) >= ouiRetry)
		if want && due {
			if err := s.refreshOUI(); err != nil {
				log.Printf("vendor list: %v (retrying in %s)", err, ouiRetry)
			}
		}
		select {
		case <-stop:
			return
		case <-t.C:
		case <-s.net.ouiKick:
		}
	}
}

// handleOUIRefresh downloads the vendor list now (Settings → General → Lookups).
func (s *Server) handleOUIRefresh(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	off := s.st.st.Settings.OUIOff
	s.st.mu.Unlock()
	if off {
		http.Error(w, "the vendor list is switched off", http.StatusConflict)
		return
	}
	err := s.refreshOUI()
	detail := "vendor list downloaded by hand"
	if err != nil {
		detail += ": " + err.Error()
	}
	s.audit.write(actor(r), clientIP(r), "network.vendor_list", "", detail)
	writeJSON(w, s.ouiStatus())
}

func (s *Server) ouiStatus() map[string]any {
	s.net.mu.Lock()
	defer s.net.mu.Unlock()
	return map[string]any{"oui_at": s.net.f.OUIAt, "oui_error": s.net.f.OUIErr, "oui_count": len(s.net.oui)}
}

func (s *Server) refreshOUI() error {
	s.net.ouiMu.Lock()
	defer s.net.ouiMu.Unlock()
	m, txt, err := s.fetchOUI()
	if err == nil {
		err = writeAtomic(s.ouiPath(), txt)
	}
	now := time.Now().Unix()
	s.net.mu.Lock()
	s.net.f.OUITry, s.net.f.OUIErr = now, ""
	if err != nil {
		s.net.f.OUIErr = err.Error()
	} else {
		s.net.oui, s.net.f.OUIAt = m, now
	}
	s.net.mu.Unlock()
	s.saveNetScan()
	return err
}

func (s *Server) fetchOUI() (map[string]string, []byte, error) {
	hc := &http.Client{Timeout: 2 * time.Minute}
	req, _ := http.NewRequest("GET", s.ouiSource(), nil)
	req.Header.Set("User-Agent", "Coremon network scan")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("vendor list: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxOUIBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(b) > maxOUIBytes {
		return nil, nil, fmt.Errorf("vendor list: too large")
	}
	m, err := parseOUI(b)
	if err != nil {
		return nil, nil, fmt.Errorf("vendor list: %w", err)
	}
	var out strings.Builder
	for k, v := range m {
		out.WriteString(k + "\t" + v + "\n")
	}
	return m, []byte(out.String()), nil
}
