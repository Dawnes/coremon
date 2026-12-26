package formbox

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestBox(t *testing.T) {
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	seal := func(form string) []byte {
		pub, ticket := b.Ticket(now)
		d, err := Seal(pub, ticket, []byte(form))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	form := `{"password":"abcdef"}`
	d := seal(form)
	if bytes.Contains(d, []byte("password")) || bytes.Contains(d, []byte("abcdef")) {
		t.Fatal("readable")
	}
	if got, err := b.Open(d, now); err != nil || strings.TrimRight(string(got), " ") != form {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := b.Open(d, now); err == nil {
		t.Error("opened twice")
	}
	if len(seal(form)) != len(seal(`{"password":"`+strings.Repeat("x", 40)+`"}`)) {
		t.Error("the size tells the length of the password")
	}
	if _, err := b.Open(seal(form), now.Add(life+2*time.Second)); err == nil {
		t.Error("opened too late")
	}
	for i := 0; i < len(d); i += 7 {
		x := seal(form)
		x[i] ^= 1
		if _, err := b.Open(x, now); err == nil {
			t.Fatalf("byte %d changed and still opened", i)
		}
	}
	for _, n := range []int{0, 1, ticketSz, ticketSz + pubSz + ivSz} {
		if _, err := b.Open(seal(form)[:n], now); err == nil {
			t.Errorf("%d bytes opened", n)
		}
	}
	other, _ := New()
	if _, err := other.Open(seal(form), now); err == nil {
		t.Error("opened with another key")
	}
	b.Open(seal(form), now)
	later := now.Add(3 * life)
	pub, ticket := b.Ticket(later)
	last, _ := Seal(pub, ticket, []byte(form))
	if _, err := b.Open(last, later); err != nil || len(b.used) != 1 {
		t.Errorf("used tickets kept: %d, %v", len(b.used), err)
	}
}
