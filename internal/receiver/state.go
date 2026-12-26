package receiver

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	keepMsgs   = 100
	keepRecent = 10
)

type State struct {
	Pairing  *Pairing `json:"pairing,omitempty"`
	LastAddr string   `json:"last_address,omitempty"`
	TokenEnc string   `json:"token,omitempty"` // protected with the Windows user's key (DPAPI)
	After    int64    `json:"after"`
	Msgs     []Msg    `json:"msgs,omitempty"` // waiting, oldest first
	Old      []Msg    `json:"old,omitempty"`  // dismissed, oldest first
	Settings Settings `json:"settings"`
}

// Settings belong to this PC; the master knows nothing of them.
type Settings struct {
	Popups      string `json:"popups,omitempty"` // off, red or all (default)
	Sound       string `json:"sound,omitempty"`  // off, red (default) or all
	NoBlink     bool   `json:"no_blink,omitempty"`
	BlinkSecs   int    `json:"blink_secs,omitempty"` // 10, 30 (default), 120 or 600
	NoAutostart bool   `json:"no_autostart,omitempty"`
	PauseUntil  int64  `json:"pause_until,omitempty"`
}

var BlinkChoices = []int{10, 30, 120, 600}

func (s Settings) BlinkTime() int {
	if slices.Contains(BlinkChoices, s.BlinkSecs) {
		return s.BlinkSecs
	}
	return 30
}

func (s Settings) PopupMode() string {
	if s.Popups == "" {
		return "all"
	}
	return s.Popups
}

func (s Settings) SoundMode() string {
	if s.Sound == "" {
		return "red"
	}
	return s.Sound
}

// Wanted picks the messages a mode (off, red, all) lets through.
func Wanted(mode string, msgs []Msg) []Msg {
	var out []Msg
	for _, m := range msgs {
		if mode == "all" || (mode == "red" && m.Level == "red") {
			out = append(out, m)
		}
	}
	return out
}

func (s Settings) Paused(now time.Time) bool { return s.PauseUntil > now.Unix() }

// PauseTomorrow is 07:00 on the next day.
func PauseTomorrow(now time.Time) time.Time {
	y, m, d := now.AddDate(0, 0, 1).Date()
	return time.Date(y, m, d, 7, 0, 0, 0, now.Location())
}

func Load(path string) *State {
	st := &State{}
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, st) != nil {
		return &State{}
	}
	if st.Pairing != nil {
		raw, err := base64.StdEncoding.DecodeString(st.TokenEnc)
		if err == nil {
			raw, err = unprotect(raw)
		}
		if err != nil || len(raw) == 0 {
			st.Pairing = nil
		} else {
			st.Pairing.Token = string(raw)
		}
	}
	return st
}

func (st *State) Save(path string) error {
	st.TokenEnc = ""
	if st.Pairing != nil {
		enc, err := protect([]byte(st.Pairing.Token))
		if err != nil {
			return err
		}
		st.TokenEnc = base64.StdEncoding.EncodeToString(enc)
	}
	b, err := json.MarshalIndent(st, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Add keeps the messages newer than After and returns them.
func (st *State) Add(msgs []Msg) []Msg {
	var fresh []Msg
	for _, m := range msgs {
		if m.Seq <= st.After {
			continue
		}
		st.After = m.Seq
		st.Msgs = append(st.Msgs, m)
		fresh = append(fresh, m)
	}
	if n := len(st.Msgs) - keepMsgs; n > 0 {
		st.Msgs = st.Msgs[n:]
	}
	return fresh
}

// Dismiss moves a waiting message to the dismissed ones.
func (st *State) Dismiss(seq int64) {
	st.Msgs = slices.DeleteFunc(st.Msgs, func(m Msg) bool {
		if m.Seq == seq {
			st.Old = append(st.Old, m)
		}
		return m.Seq == seq
	})
	st.trimOld()
}

func (st *State) DismissAll() {
	st.Old = append(st.Old, st.Msgs...)
	st.Msgs = nil
	st.trimOld()
}

func (st *State) trimOld() {
	slices.SortFunc(st.Old, func(a, b Msg) int { return cmp.Compare(a.Seq, b.Seq) })
	if n := len(st.Old) - keepRecent; n > 0 {
		st.Old = slices.Clone(st.Old[n:])
	}
}

// Find returns a message and whether it still waits.
func (st *State) Find(seq int64) (*Msg, bool) {
	for i, l := range [][]Msg{st.Msgs, st.Old} {
		for _, m := range l {
			if m.Seq == seq {
				return &m, i == 0
			}
		}
	}
	return nil, false
}

type Recent struct {
	Msg
	Waiting bool
}

// Recent is the last 10 messages, newest first, and any older one that still
// waits.
func (st *State) Recent() []Recent {
	var out []Recent
	for _, m := range st.Msgs {
		out = append(out, Recent{m, true})
	}
	for _, m := range st.Old {
		out = append(out, Recent{m, false})
	}
	slices.SortFunc(out, func(a, b Recent) int { return cmp.Compare(b.Seq, a.Seq) })
	n := 0
	return slices.DeleteFunc(out, func(m Recent) bool { n++; return n > keepRecent && !m.Waiting })
}

// Level is red when a High or Urgent message waits, amber for any other, else "".
func (st *State) Level() string {
	lv := ""
	for _, m := range st.Msgs {
		if m.Level == "red" {
			return "red"
		}
		lv = "amber"
	}
	return lv
}

// Unpaired forgets the master; its messages go with it.
func (st *State) Unpaired() {
	st.Pairing, st.TokenEnc, st.After, st.Msgs, st.Old = nil, "", 0, nil, nil
}
