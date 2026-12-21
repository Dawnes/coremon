package receiver

import (
	"path/filepath"
	"testing"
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
