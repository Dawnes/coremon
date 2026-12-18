package master

import (
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const debSample = `{
 "openssh": {
  "CVE-2007-2768": {"releases": {"bookworm": {"status": "open", "urgency": "unimportant"}, "trixie": {"status": "open", "urgency": "unimportant"}}},
  "CVE-2023-0001": {"releases": {"bookworm": {"status": "open", "urgency": "low", "nodsa": "Minor issue", "nodsa_reason": "ignored"}}},
  "CVE-2024-0002": {"releases": {"bookworm": {"status": "resolved", "fixed_version": "1:9.2p1-2+deb12u11", "urgency": "medium"}}},
  "CVE-2024-0003": {"releases": {"bookworm": {"status": "resolved", "fixed_version": "0", "urgency": "not yet assigned"}}},
  "TEMP-0000001-ABCDEF": {"releases": {"bookworm": {"status": "open"}}}
 },
 "nginx": {"CVE-2025-1111": {"releases": {"bookworm": {"status": "open", "urgency": "high"}}}}
}`

func TestParseDebTracker(t *testing.T) {
	got, err := parseDebTracker(strings.NewReader(debSample), map[string]bool{"bookworm|openssh": true})
	if err != nil {
		t.Fatal(err)
	}
	b := got["bookworm|openssh"]
	if len(got) != 1 || len(b) != 4 || b["CVE-2023-0001"].NoDSA != "Minor issue" || b["CVE-2024-0002"].Fixed != "1:9.2p1-2+deb12u11" {
		t.Fatalf("%+v", got)
	}
	if _, err := parseDebTracker(strings.NewReader(debSample), map[string]bool{"trixie|samba": true}); err == nil {
		t.Fatal("no data accepted")
	}
	if _, err := parseDebTracker(strings.NewReader(`[1]`), map[string]bool{"bookworm|openssh": true}); err == nil {
		t.Fatal("not an object accepted")
	}
}

func TestDebApply(t *testing.T) {
	cmp := verCmp("Debian:12")
	inst := "1:9.2p1-2+deb12u10"
	cases := []struct {
		e                *debEntry
		kev              bool
		keep, minor      bool
		fixed, deb, from string
	}{
		{&debEntry{Status: "open", Urgency: "unimportant"}, false, true, true, "", "unimportant", "1:9.9p1-1"},
		{&debEntry{Status: "open", NoDSA: "Minor issue", Reason: "ignored"}, false, true, true, "", "no fix planned (minor issue)", ""},
		{&debEntry{Status: "open", NoDSA: "Minor issue", Reason: "postponed"}, false, true, true, "", "fix postponed to a later update", ""},
		{&debEntry{Status: "open", Urgency: "unimportant"}, true, true, true, "", "unimportant", ""},
		{&debEntry{Status: "open", NoDSA: "Minor issue"}, true, true, false, "", "no fix planned (minor issue)", ""},
		{&debEntry{Status: "open", Urgency: "low"}, false, true, false, "", "low urgency", ""},
		{&debEntry{Status: "resolved", Fixed: "1:9.2p1-2+deb12u11", Urgency: "medium"}, false, true, false, "1:9.2p1-2+deb12u11", "medium urgency", "1:10.0p1-1"},
		{&debEntry{Status: "resolved", Fixed: "1:9.2p1-2+deb12u9"}, false, false, false, "", "", ""},
		{&debEntry{Status: "resolved", Fixed: "0"}, false, false, false, "", "", ""},
	}
	for i, x := range cases {
		c := &cveView{ID: "CVE-1", KEV: x.kev, Fixed: x.from}
		keep := debApply(c, x.e, inst, cmp)
		if keep != x.keep || (keep && (c.Minor != x.minor || c.Fixed != x.fixed || c.Deb != x.deb)) {
			t.Errorf("case %d: keep %v minor %v fixed %q deb %q", i, keep, c.Minor, c.Fixed, c.Deb)
		}
	}
}

func TestDebTrackerRefresh(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 3 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		zw := gzip.NewWriter(w)
		zw.Write([]byte(debSample))
		zw.Close()
	}))
	defer srv.Close()
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.cfg.DebURL = srv.URL
	s.loadVulns()
	ctx := context.Background()
	keys := map[string]bool{"Debian:12|openssh|1:9.2p1-2+deb12u10": true, "Ubuntu:26.04:LTS|sudo|1.9": true}
	s.refreshDebTracker(ctx, keys, true)
	d := &s.vul.d
	if calls != 1 || d.DebErr != "" || len(d.Deb["bookworm|openssh"]) != 4 {
		t.Fatalf("first: calls %d err %q %v", calls, d.DebErr, d.Deb)
	}
	s.refreshDebTracker(ctx, keys, true)
	if calls != 1 || !s.vul.debSkipped {
		t.Fatal("downloaded again within the hour")
	}
	keys["Debian:12|nginx|1.22.1-9"] = true
	s.refreshDebTracker(ctx, keys, false)
	if calls != 2 || len(d.Deb["bookworm|nginx"]) != 1 {
		t.Fatalf("new package: calls %d", calls)
	}
	d.DebAt = time.Now().Add(-2 * time.Hour).Unix()
	s.refreshDebTracker(ctx, keys, true)
	if calls != 3 || d.DebErr == "" || len(d.Deb["bookworm|openssh"]) != 4 {
		t.Fatalf("failed download must keep the data: %q %v", d.DebErr, d.Deb)
	}
	if st := s.vulnStatus(1); st["deb_error"] == "" {
		t.Fatal("status without the error")
	}
}
