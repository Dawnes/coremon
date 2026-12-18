package master

// Debian's own security tracker (security-tracker.debian.org): per release
// and source package, whether a CVE is open or fixed (and in which version,
// LTS included), its urgency and whether Debian ships no fix for it
// ("no-dsa"). Downloaded with the CVE checks; only the releases and source
// packages in use are kept, in vulns.json.

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	debTrackerURL   = "https://security-tracker.debian.org/tracker/data/json"
	debTrackerFresh = time.Hour // Check now within this uses the data it has
	debTrackerMax   = 600 << 20
)

var debCodenames = map[string]string{"10": "buster", "11": "bullseye", "12": "bookworm", "13": "trixie", "14": "forky", "15": "duke"}

type debEntry struct {
	Status  string `json:"s"`           // open, resolved, undetermined
	Fixed   string `json:"f,omitempty"` // "0": never affected
	Urgency string `json:"u,omitempty"`
	NoDSA   string `json:"n,omitempty"` // e.g. "Minor issue"
	Reason  string `json:"r,omitempty"` // ignored, postponed
}

func debRelease(eco string) string {
	v, ok := strings.CutPrefix(eco, "Debian:")
	if !ok {
		return ""
	}
	return debCodenames[v]
}

func debNeeded(keys map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range keys {
		p := strings.SplitN(k, "|", 3)
		if len(p) == 3 {
			if rel := debRelease(p[0]); rel != "" {
				out[rel+"|"+p[1]] = true
			}
		}
	}
	return out
}

func (s *Server) refreshDebTracker(ctx context.Context, keys map[string]bool, full bool) {
	need := debNeeded(keys) // "bookworm|openssh"
	if len(need) == 0 {
		return
	}
	s.vul.mu.Lock()
	d := &s.vul.d
	recent := d.DebAt > 0 && time.Since(time.Unix(d.DebAt, 0)) < debTrackerFresh && d.DebErr == ""
	missing := false
	for k := range need {
		if _, ok := d.Deb[k]; !ok {
			missing = true
		}
	}
	s.vul.mu.Unlock()
	if recent && !missing {
		s.vul.mu.Lock()
		s.vul.debSkipped = true
		s.vul.mu.Unlock()
		return
	}
	if !full && !missing { // a run for new packages only: the kept data covers them

		return
	}
	got, err := s.fetchDebTracker(ctx, need)
	s.vul.mu.Lock()
	defer s.vul.mu.Unlock()
	d.DebTry = time.Now().Unix()
	if err != nil {
		d.DebErr = err.Error() // the data there is stays in use
		return
	}
	if full || d.Deb == nil {
		d.Deb = map[string]map[string]*debEntry{}
	}
	for k := range need {
		if got[k] == nil {
			got[k] = map[string]*debEntry{} // known to the tracker without CVEs, or not at all
		}
		d.Deb[k] = got[k]
	}
	d.DebAt, d.DebErr = d.DebTry, ""
}

func (s *Server) fetchDebTracker(ctx context.Context, need map[string]bool) (map[string]map[string]*debEntry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base(s.cfg.DebURL, debTrackerURL), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("Debian security tracker: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Debian security tracker: %s", resp.Status)
	}
	var body io.Reader = resp.Body
	if resp.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("Debian security tracker: %w", err)
		}
		defer zr.Close()
		body = zr
	}
	out, err := parseDebTracker(io.LimitReader(body, debTrackerMax), need)
	if err != nil {
		return nil, fmt.Errorf("Debian security tracker: %w", err)
	}
	return out, nil
}

type debTrackerCVE struct {
	Releases map[string]struct {
		Status  string `json:"status"`
		Fixed   string `json:"fixed_version"`
		Urgency string `json:"urgency"`
		NoDSA   string `json:"nodsa"`
		Reason  string `json:"nodsa_reason"`
	} `json:"releases"`
}

func parseDebTracker(r io.Reader, need map[string]bool) (map[string]map[string]*debEntry, error) {
	rels := map[string]map[string]bool{} // source → codenames
	for k := range need {
		rel, src, _ := strings.Cut(k, "|")
		if rels[src] == nil {
			rels[src] = map[string]bool{}
		}
		rels[src][rel] = true
	}
	dec := json.NewDecoder(r) // a stream: the whole file is far larger than what is kept
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("not the tracker's JSON")
	}
	out := map[string]map[string]*debEntry{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		src, _ := t.(string)
		want := rels[src]
		if want == nil {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return nil, err
			}
			continue
		}
		var cves map[string]debTrackerCVE
		if err := dec.Decode(&cves); err != nil {
			return nil, err
		}
		for id, c := range cves {
			if !strings.HasPrefix(id, "CVE-") {
				continue
			}
			for rel, x := range c.Releases {
				if !want[rel] {
					continue
				}
				k := rel + "|" + src
				if out[k] == nil {
					out[k] = map[string]*debEntry{}
				}
				out[k][id] = &debEntry{Status: x.Status, Fixed: x.Fixed, Urgency: x.Urgency, NoDSA: x.NoDSA, Reason: x.Reason}
			}
		}
	}
	if len(out) == 0 && len(need) > 0 {
		return nil, errors.New("no data for the Debian releases in use")
	}
	return out, nil
}

func debApply(c *cveView, e *debEntry, installed string, cmp func(a, b string) int) bool {
	switch e.Status {
	case "resolved":
		if e.Fixed == "" || e.Fixed == "0" || cmp(e.Fixed, installed) <= 0 {
			return false
		}
		c.Fixed = e.Fixed
	case "open", "undetermined":
		c.Fixed = "" // no fix for this release, whatever unstable has
	}
	switch {
	case e.NoDSA != "":
		c.Deb = "no fix planned (" + strings.ToLower(e.NoDSA) + ")"
		if e.Reason == "postponed" {
			c.Deb = "fix postponed to a later update"
		}
		c.Minor = !c.KEV // affected but minor: exploited, it still counts
	case e.Urgency == "unimportant" || e.Urgency == "end-of-life":
		c.Deb = e.Urgency
		c.Minor = true
	case e.Urgency != "" && e.Urgency != "not yet assigned":
		c.Deb = strings.TrimSuffix(e.Urgency, "*") + " urgency"
	}
	return true
}
