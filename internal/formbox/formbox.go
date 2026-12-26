// Package formbox encrypts the forms with an account password, on top of TLS,
// so the password does not end up in the logs of a system that opens TLS.
// It does not replace TLS: whoever can change the page can still get at it.
package formbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sync"
	"time"
)

const (
	life     = 2 * time.Minute
	ticketSz = 8 + 16 + 32 // expiry, random, MAC
	pubSz    = 65
	ivSz     = 12
	block    = 512
)

var ErrForm = errors.New("cannot read this form")

// Box holds a key that only exists in memory.
type Box struct {
	priv *ecdh.PrivateKey
	mac  []byte

	mu   sync.Mutex
	used map[string]time.Time // tickets that were used, until they expire
	next time.Time
}

func New() (*Box, error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	b := &Box{priv: k, mac: make([]byte, 32), used: map[string]time.Time{}}
	_, err = rand.Read(b.mac)
	return b, err
}

// Ticket returns the public key and a value that is good for one form.
func (b *Box) Ticket(now time.Time) (pub, ticket []byte) {
	t := make([]byte, 24, ticketSz)
	binary.BigEndian.PutUint64(t, uint64(now.Add(life).Unix()))
	rand.Read(t[8:])
	return b.priv.PublicKey().Bytes(), append(t, b.sum(t)...)
}

func (b *Box) sum(t []byte) []byte {
	h := hmac.New(sha256.New, b.mac)
	h.Write(t)
	return h.Sum(nil)
}

// Open decrypts a form: ticket, public key of the browser, IV, AES-GCM data.
func (b *Box) Open(data []byte, now time.Time) ([]byte, error) {
	if len(data) < ticketSz+pubSz+ivSz {
		return nil, ErrForm
	}
	t, rest := data[:ticketSz], data[ticketSz:]
	exp := time.Unix(int64(binary.BigEndian.Uint64(t)), 0)
	if !hmac.Equal(t[24:], b.sum(t[:24])) || now.After(exp) {
		return nil, ErrForm
	}
	pub, err := ecdh.P256().NewPublicKey(rest[:pubSz])
	if err != nil {
		return nil, ErrForm
	}
	g, err := aead(b.priv, pub, t)
	if err != nil {
		return nil, ErrForm
	}
	plain, err := g.Open(nil, rest[pubSz:pubSz+ivSz], rest[pubSz+ivSz:], nil)
	if err != nil {
		return nil, ErrForm
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.After(b.next) {
		for k, e := range b.used {
			if now.After(e) {
				delete(b.used, k)
			}
		}
		b.next = now.Add(life)
	}
	if _, twice := b.used[string(t)]; twice {
		return nil, ErrForm
	}
	b.used[string(t)] = exp
	return plain, nil
}

// Seal is what the website does in formbox.js. Go code only needs it to sign in as a browser would.
func Seal(pub, ticket, form []byte) ([]byte, error) {
	to, err := ecdh.P256().NewPublicKey(pub)
	if err != nil {
		return nil, err
	}
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	g, err := aead(k, to, ticket)
	if err != nil {
		return nil, err
	}
	iv := make([]byte, ivSz)
	rand.Read(iv)
	// Spaces up to a fixed size hide how long the password is.
	padded := append([]byte{}, form...)
	for len(padded)%block != 0 {
		padded = append(padded, ' ')
	}
	out := append(append(append([]byte{}, ticket...), k.PublicKey().Bytes()...), iv...)
	return g.Seal(out, iv, padded, nil), nil
}

func aead(priv *ecdh.PrivateKey, pub *ecdh.PublicKey, ticket []byte) (cipher.AEAD, error) {
	shared, err := priv.ECDH(pub)
	if err != nil {
		return nil, err
	}
	key := sha256.Sum256(append(shared, ticket...))
	c, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(c)
}
