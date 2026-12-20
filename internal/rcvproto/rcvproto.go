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

// Level is the tray colour of a message: red for High and Urgent, else amber.
func Level(prio int) string {
	if prio >= 4 {
		return "red"
	}
	return "amber"
}
