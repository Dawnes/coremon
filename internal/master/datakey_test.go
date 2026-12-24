package master

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeDataKey(t *testing.T) string {
	t.Helper()
	b := make([]byte, dataKeySize)
	rand.Read(b)
	p := filepath.Join(t.TempDir(), "data.key")
	os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(b)+"\n"), 0o600)
	t.Cleanup(func() { dataKey.Store(nil) })
	return p
}

func TestDataKeyFile(t *testing.T) {
	p := makeDataKey(t)
	if err := UseDataKey(filepath.Join(t.TempDir(), "none")); err != nil || encryptedAtRest() {
		t.Errorf("no key file: %v", err)
	}
	if err := UseDataKey(p); err != nil || !encryptedAtRest() {
		t.Errorf("key file: %v", err)
	}
	for _, bad := range []string{"", "hello", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		os.WriteFile(p, []byte(bad), 0o600)
		if err := UseDataKey(p); err == nil || encryptedAtRest() {
			t.Errorf("key %q accepted", bad)
		}
	}
}

func TestEncryptionAtRest(t *testing.T) {
	pub, _ := keys(t)
	key, other := makeDataKey(t), makeDataKey(t)

	// A master with every kind of file and two backups.
	if err := UseDataKey(key); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	dir := s.cfg.DataDir
	if err := s.generateKey(); err != nil {
		t.Fatal(err)
	}
	next := s.desiredPins()[1]
	if _, err := s.runBackup(false); err != nil {
		t.Fatal(err)
	}
	files, m, _ := s.snapshot()
	archive, _ := packBackup(files, m)
	if err := s.writeVerified(backupBefore, archive); err != nil {
		t.Fatal(err)
	}
	s.markChecks()
	s.saveChecks()
	fp := caFingerprint(loadCA(dir).cert)
	paths := func() []string {
		var out []string
		for _, n := range atRestFiles {
			if n != "tls-next.key" { // no longer made
				out = append(out, filepath.Join(dir, n))
			}
		}
		return append(out, filepath.Join(s.backupDir(), s.loadBackupIndex().Slots[0]), filepath.Join(s.backupDir(), backupBefore))
	}
	all := func() {
		t.Helper()
		for _, p := range paths() {
			if b, err := os.ReadFile(p); err != nil || !isSealed(b) {
				t.Errorf("%s is not encrypted: %v", filepath.Base(p), err)
			}
		}
	}
	all()
	cfg := Config{DataDir: dir, SigningKeyPath: s.cfg.SigningKeyPath, Version: "0.3.25"}
	open := func() (*Server, error) { return New(cfg) }

	// A restart reads them all back.
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	all()
	if s.desiredPins()[1] != next || caFingerprint(loadCA(dir).cert) != fp || s.st.userByName(adminName) == nil {
		t.Error("something changed by the restart")
	}
	if s.describe(1, s.loadBackupIndex().Slots[0]) == nil || s.describe(0, backupBefore) == nil {
		t.Error("the encrypted backups cannot be read")
	}

	// Everything written later is encrypted too, also the new certificate.
	if _, err := s.runBackup(false); err != nil {
		t.Fatal(err)
	}
	if err := s.newCA("admin", ""); err != nil {
		t.Fatal(err)
	}
	s.markChecks()
	s.saveChecks()
	if _, _, err := s.switchKey(); err != nil {
		t.Fatal(err)
	}
	if err := s.generateKey(); err != nil {
		t.Fatal(err)
	}
	all()
	if s, err = open(); err != nil {
		t.Fatal(err)
	}
	if _, err := ShowState(dir); err != nil {
		t.Errorf("show-state: %v", err)
	}
	if pw, err := ResetPassword(dir, "admin"); err != nil || pw == "" {
		t.Errorf("reset: %v", err)
	}
	all()

	// Without the key, or with another one, it does not start and changes nothing.
	before := map[string][]byte{}
	for _, p := range paths() {
		before[p], _ = os.ReadFile(p)
	}
	for _, c := range []struct{ path, want string }{{filepath.Join(dir, "nokey"), "is missing"}, {other, "not the right one"}} {
		UseDataKey(c.path)
		if _, err := open(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("start: %v, want %q", err, c.want)
		}
		if _, err := ShowState(dir); err == nil {
			t.Error("show-state without the right key")
		}
	}
	for p, b := range before {
		if now, _ := os.ReadFile(p); !bytes.Equal(now, b) {
			t.Errorf("%s was changed", filepath.Base(p))
		}
	}

	// A backup holds the plain files: it restores on a master with another key.
	UseDataKey(key)
	files, m, err = s.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for n, b := range files {
		if isSealed(b) {
			t.Errorf("%s in a backup needs this master's key", n)
		}
	}
	want := s.desiredPins()
	UseDataKey(other)
	s2 := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	if err := s2.restore(&preparedRestore{files: files, m: m, source: "x"}, "admin", ""); err != nil {
		t.Fatal(err)
	}
	dir = s2.cfg.DataDir
	for _, n := range atRestFiles {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil && !isSealed(b) {
			t.Errorf("%s is not encrypted after a restore", n)
		}
	}
	cfg.DataDir = dir
	if s2, err = open(); err != nil || s2.desiredPins() != want {
		t.Errorf("start after the restore: %v", err)
	}
}

func TestOldShortBackupPassword(t *testing.T) {
	if backupPasswordProblem("abcde") == "" || backupPasswordProblem("abcdef") != "" {
		t.Error("the minimum is 6 characters")
	}
	enc, err := encryptBackup([]byte("x"), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := decryptBackup(enc, "abc"); err != nil || string(b) != "x" {
		t.Errorf("a file with a short password no longer opens: %v", err)
	}
}
