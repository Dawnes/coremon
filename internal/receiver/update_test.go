package receiver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/sign"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		v, cur string
		want   bool
	}{{"0.1.1", "0.1.0", true}, {"0.1.10", "0.1.9", true}, {"0.1.0", "0.1.0", false}, {"0.1.0", "0.1.1", false}, {"0.1.1", "0.1.0-dev", true}, {"bad", "0.1.0", false}} {
		if got := Newer(c.v, c.cur); got != c.want {
			t.Errorf("%s vs %s: %v", c.v, c.cur, got)
		}
	}
}

func TestUpdateVerifyAndReplace(t *testing.T) {
	pubS, privS, _ := sign.GenerateKey()
	pub, _ := sign.ParsePublic(pubS)
	priv, _ := sign.ParsePrivate(privS)
	body := []byte("new receiver binary")
	sum := sha256.Sum256(body)
	hexSum := hex.EncodeToString(sum[:])
	o := &Offer{Version: "0.1.1", Size: int64(len(body)), SHA256: hexSum,
		Signature: sign.Sign(priv, sign.Message("receiver", "coremon-receiver.exe", "0.1.1", "windows", "amd64", hexSum))}
	if err := verifyBinary(pub, o, body); err != nil {
		t.Fatal(err)
	}
	if err := verifyBinary(pub, o, []byte("new receiver binarY")); err == nil {
		t.Fatal("damaged download accepted")
	}
	bad := *o
	bad.Version = "0.1.2"
	if err := verifyBinary(pub, &bad, body); err == nil || !strings.Contains(err.Error(), "signed") {
		t.Fatalf("signature for another version accepted: %v", err)
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	o.URL = srv.URL + "/x.exe"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := Download(ctx, o, nil); err == nil {
		t.Fatal("download without a release key")
	}

	exe := filepath.Join(t.TempDir(), "coremon-receiver.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	if err := Replace(exe, body); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(body) {
		t.Fatal("not replaced")
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old" {
		t.Fatal("old copy missing")
	}
}

func TestWanted(t *testing.T) {
	msgs := []Msg{{Seq: 1, Level: "amber"}, {Seq: 2, Level: "red"}}
	if len(Wanted("all", msgs)) != 2 || len(Wanted("red", msgs)) != 1 || Wanted("off", msgs) != nil {
		t.Fatal("wanted")
	}
	var s Settings
	if s.PopupMode() != "all" || s.SoundMode() != "red" {
		t.Fatal("defaults")
	}
	now := time.Date(2026, 12, 20, 23, 30, 0, 0, time.Local)
	if p := PauseTomorrow(now); p.Day() != 21 || p.Hour() != 7 {
		t.Fatalf("tomorrow %v", p)
	}
}
