package receiver

import (
	"path/filepath"
	"strconv"
	"testing"

	"coremon/internal/rcvproto"
)

func TestNormAddress(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.10":                 "https://192.168.1.10:8444",
		" coremon.home:8443 ":          "https://coremon.home:8443",
		"https://coremon.home/#/cards": "https://coremon.home:8444",
		"[fd00::5]:443":                "https://[fd00::5]:443",
		"fd00::5":                      "https://[fd00::5]:8444",
	} {
		if got, err := NormAddress(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for in, want := range map[string]string{
		"https://192.168.1.10:8444": "192.168.1.10",
		"https://coremon.home:8443": "coremon.home:8443",
		"https://[fd00::5]:8444":    "fd00::5",
	} {
		if got := ShowAddress(in); got != want {
			t.Errorf("show %q: %q", in, got)
		}
	}
	for _, bad := range []string{"", "http://coremon.home", "host:99999"} {
		if _, err := NormAddress(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := &State{Pairing: &Pairing{Address: "https://m", ID: "rc_1", Token: "secret"}}
	st.Add([]Msg{{Seq: 1, Level: "amber"}, {Seq: 2, Level: "red"}})
	if st.Add([]Msg{{Seq: 2}}) != nil || st.After != 2 || st.Level() != "red" {
		t.Fatalf("add: %+v", st)
	}
	st.Dismiss(2)
	if st.Level() != "amber" {
		t.Fatal("level after dismiss")
	}
	if err := st.Save(path); err != nil {
		t.Fatal(err)
	}
	got := Load(path)
	if got.Pairing == nil || got.Pairing.Token != "secret" || got.After != 2 || len(got.Msgs) != 1 {
		t.Fatalf("loaded %+v", got)
	}
	for i := int64(3); i < 3+keepMsgs+10; i++ {
		got.Add([]Msg{{Seq: i}})
	}
	if len(got.Msgs) != keepMsgs {
		t.Fatalf("%d kept", len(got.Msgs))
	}
	got.Unpaired()
	if got.Pairing != nil || got.After != 0 || got.Msgs != nil {
		t.Fatal("unpaired")
	}
}

func TestBlinkTime(t *testing.T) {
	for in, want := range map[int]int{0: 30, 10: 10, 30: 30, 120: 120, 600: 600, 45: 30, -1: 30} {
		if got := (Settings{BlinkSecs: in}).BlinkTime(); got != want {
			t.Errorf("BlinkTime(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestRecent(t *testing.T) {
	seqs := func(st *State) string {
		s := ""
		for _, m := range st.Recent() {
			s += strconv.FormatInt(m.Seq, 10)
			if m.Waiting {
				s += "w"
			}
			s += " "
		}
		return s
	}
	st := &State{Pairing: &Pairing{ID: "rc_1", Token: "x"}}
	for i := int64(1); i <= 4; i++ {
		st.Add([]Msg{{Seq: i, Level: "red"}})
	}
	st.Dismiss(4)
	st.Dismiss(2)
	st.Dismiss(99)
	if got := seqs(st); got != "4 3w 2 1w " || st.Level() != "red" {
		t.Fatalf("recent: %q", got)
	}
	if m, waiting := st.Find(2); m == nil || waiting {
		t.Fatal("a dismissed message is not found")
	}
	if m, waiting := st.Find(3); m == nil || !waiting {
		t.Fatal("a waiting message is not found")
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := st.Save(path); err != nil {
		t.Fatal(err)
	}
	st = Load(path)
	if got := seqs(st); got != "4 3w 2 1w " {
		t.Fatalf("after a restart: %q", got)
	}
	st.DismissAll()
	for i := int64(5); i <= 12; i++ {
		st.Add([]Msg{{Seq: i}})
	}
	if got := seqs(st); got != "12w 11w 10w 9w 8w 7w 6w 5w 4 3 " {
		t.Fatalf("last 10: %q", got)
	}
	for i := int64(13); i <= 18; i++ {
		st.Add([]Msg{{Seq: i}})
	}
	if n := len(st.Recent()); n != 14 {
		t.Fatalf("%d shown, 14 wait", n)
	}
	st.DismissAll()
	if len(st.Old) != keepRecent || st.Level() != "" || st.Recent()[0].Seq != 18 {
		t.Fatalf("all dismissed: %+v", st)
	}
	st.Unpaired()
	if len(st.Recent()) != 0 {
		t.Fatal("messages left after unpairing")
	}
}

func TestHealthWords(t *testing.T) {
	words := func(h rcvproto.Health) string {
		s := HealthHead(h) + " |"
		for _, p := range HealthNotes(h) {
			s += " " + p.Text + ","
		}
		for _, f := range HealthFacts(h) {
			s += " |"
			for _, p := range f.Parts {
				s += " " + p.Text
			}
		}
		return s
	}
	for want, h := range map[string]rcvproto.Health{
		"No devices to check yet | | No updates | No reboots needed":            {},
		"1 of 1 device OK | | No updates | No reboots needed | Internet online": {Total: 1, OK: 1, Net: "Internet", NetState: "ok"},
		"All 3 devices OK | | 1 update | 1 reboot required":                     {Total: 3, OK: 3, Updates: 1, Reboots: 1},
		"0 of 6 devices OK | 1 down, 1 problem, 1 attention, 1 unreachable, 1 in maintenance, 1 unknown, | 5 updates 2 security | No reboots needed | WAN offline": {
			Total: 6, Down: 1, Problem: 1, Attention: 1, Unreachable: 1, Maint: 1, Unknown: 1, Updates: 5, Security: 2, Net: "WAN", NetState: "down"},
	} {
		if got := words(h); got != want {
			t.Errorf("%q\nwant %q", got, want)
		}
	}
}
