// Package rcvproto holds what the master and the Coremon Receiver (the
// Windows tray app) must compute the same way.
package rcvproto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// NormCode drops dashes and spaces and upper-cases a pairing code.
func NormCode(c string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '-' || r == ' ':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 32
		}
		return r
	}, c)
}

// Proof binds a pairing code to the CA certificate the app saw: only someone
// who knows the code can make it, and only for that CA.
func Proof(code string, caDER []byte) string {
	sum := sha256.Sum256(caDER)
	h := hmac.New(sha256.New, []byte(NormCode(code)))
	h.Write(sum[:])
	return hex.EncodeToString(h.Sum(nil))
}

// Confirm is the master's answer to a pairing: it shows the app that the
// master knows the code too, for the CA the app saw, this request (nonce) and
// the ID and token it hands out. The label keeps it apart from Proof.
func Confirm(code string, caDER []byte, nonce, id, token string) string {
	sum := sha256.Sum256(caDER)
	h := hmac.New(sha256.New, []byte(NormCode(code)))
	h.Write([]byte("coremon-receiver master confirm v1\x00"))
	h.Write(sum[:])
	for _, s := range []string{nonce, id, token} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ValidNonce is 64 hex characters (32 random bytes).
func ValidNonce(n string) bool {
	if len(n) != 64 {
		return false
	}
	_, err := hex.DecodeString(n)
	return err == nil
}

// Health is the health bar: how many devices are in each state, and what
// there is to do.
type Health struct {
	Total       int `json:"total"`
	OK          int `json:"ok"`
	Attention   int `json:"att"`
	Problem     int `json:"prob"`
	Down        int `json:"down"`
	Unreachable int `json:"unr"`
	Maint       int `json:"maint"`
	Unknown     int `json:"unk"`

	Updates  int    `json:"updates"`
	Security int    `json:"security"`
	Reboots  int    `json:"reboots"`
	Net      string `json:"net,omitempty"`       // the name of the internet connection, when it is shown
	NetState string `json:"net_state,omitempty"` // wait, ok, partial or down
}

// Level is the tray colour of a message: red for High and Urgent, else amber.
func Level(prio int) string {
	if prio >= 4 {
		return "red"
	}
	return "amber"
}
