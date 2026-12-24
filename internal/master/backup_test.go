package master

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupSlots(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	var made []string
	for i := 0; i < 4; i++ {
		if _, err := s.runBackup(false); err != nil {
			t.Fatal(err)
		}
		made = append(made, s.loadBackupIndex().Slots[0])
	}
	idx := s.loadBackupIndex()
	if idx.Slots != [3]string{made[3], made[2], made[1]} {
		t.Fatalf("slots %v, made %v", idx.Slots, made)
	}
	if _, err := os.Stat(filepath.Join(s.backupDir(), made[0])); err == nil {
		t.Error("the oldest backup was not removed")
	}
	st, _ := os.Stat(s.backupDir())
	if st.Mode().Perm() != 0o700 && os.PathSeparator == '/' {
		t.Errorf("folder mode %v", st.Mode().Perm())
	}
	if _, err := s.deleteBackup(2); err != nil {
		t.Fatal(err)
	}
	if idx := s.loadBackupIndex(); idx.Slots[1] != "" || idx.Slots[2] != made[1] {
		t.Fatalf("after delete: %v", idx.Slots)
	}
	s.runBackup(false)
	if idx := s.loadBackupIndex(); idx.Slots[1] != made[3] || idx.Slots[2] != made[1] {
		t.Fatalf("after the next backup: %v", idx.Slots)
	}
	if s.describe(1, s.loadBackupIndex().Slots[0]) == nil {
		t.Error("slot 1 not readable")
	}
}

func TestBackupSchedule(t *testing.T) {
	loc := time.FixedZone("CET", 3600)
	tue := time.Date(2026, 11, 10, 14, 0, 0, 0, loc)
	cases := map[string]time.Time{
		"daily":   time.Date(2026, 11, 11, 1, 0, 0, 0, loc),
		"weekly":  time.Date(2026, 11, 16, 1, 0, 0, 0, loc),
		"monthly": time.Date(2026, 12, 1, 1, 0, 0, 0, loc),
	}
	for sched, want := range cases {
		if got := nextBackupAfter(sched, "01:00", tue, loc); !got.Equal(want) {
			t.Errorf("%s: %v, want %v", sched, got, want)
		}
	}
	if got := nextBackupAfter("daily", "23:30", tue, loc); !got.Equal(time.Date(2026, 11, 10, 23, 30, 0, 0, loc)) {
		t.Errorf("daily at 23:30: %v", got)
	}
	if got := nextBackupAfter("daily", "bad", tue, loc); got.Hour() != 1 {
		t.Errorf("invalid time not 01:00: %v", got)
	}
	if len(backupTimes) != 48 || backupTimes[1] != "00:30" || backupTimes[47] != "23:30" || validBackupAt("01:15") {
		t.Errorf("times: %v", backupTimes)
	}
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	if sched, at := s.backupSchedule(); sched != "weekly" || at != "01:00" {
		t.Fatalf("default schedule %q at %q", sched, at)
	}
	s.ensureBackupDir()
	s.saveBackupIndex(backupIndex{LastAuto: time.Now().Add(-8 * 24 * time.Hour).Unix()})
	s.backupTick(time.Now())
	if s.loadBackupIndex().Slots[0] == "" {
		t.Fatal("missed weekly backup not made")
	}
	s.backupTick(time.Now())
	if s.loadBackupIndex().Slots[1] != "" {
		t.Error("backup made twice")
	}
	s.st.mu.Lock()
	s.st.st.Settings.BackupSchedule = "off"
	s.st.mu.Unlock()
	s.saveBackupIndex(backupIndex{Slots: s.loadBackupIndex().Slots, LastAuto: 1})
	s.backupTick(time.Now())
	if s.loadBackupIndex().Slots[1] != "" {
		t.Error("backup made while off")
	}
}

func TestBackupDownloadAndRestore(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	exited := make(chan int, 1)
	s.exit = func(code int) { exited <- code }
	s.st.mu.Lock()
	s.st.st.Agents["a_1"] = &Agent{ID: "a_1", Name: "web-01", Status: StatusActive}
	s.st.mu.Unlock()
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pwb, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	admin := newUIClient(t, srv.URL)
	admin.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pwb))+`"}`)
	step := func() int64 { return time.Now().Unix() / 30 }

	if code, body := admin.do("POST", "/api/ui/backups/download", `{"code":"123456","password":"secret"}`); code != 403 || !strings.Contains(body, "2FA") {
		t.Fatalf("download without 2FA: %d %s", code, body)
	}
	_, body := admin.do("POST", "/api/ui/account/2fa/start", `{}`)
	var en struct{ Secret string }
	json.Unmarshal([]byte(body), &en)
	admin.do("POST", "/api/ui/account/2fa/enable", `{"code":"`+totpCode(en.Secret, step())+`"}`)
	if code, _ := admin.do("POST", "/api/ui/backups/download", `{"code":"`+totpCode(en.Secret, step()+1)+`","password":"abcde"}`); code != 400 {
		t.Errorf("5-character password accepted: %d", code)
	}
	if code, _ := admin.do("POST", "/api/ui/backups/download", `{"code":"000000","password":"secret"}`); code != 401 {
		t.Fatalf("wrong code: %d", code)
	}
	req, _ := http.NewRequest("POST", srv.URL+"/api/ui/backups/download", strings.NewReader(`{"code":"`+totpCode(en.Secret, step()+1)+`","password":"secret"}`))
	req.Header.Set("X-Coremon", "1")
	resp, err := admin.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), ".cmbak") || !bytes.HasPrefix(file, []byte(backupEncMagic)) {
		t.Fatalf("download: %d %q", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
	if bytes.Contains(file, []byte("web-01")) {
		t.Fatal("downloaded file is not encrypted")
	}

	admin.do("POST", "/api/ui/users", `{"name":"later","role":"viewer","password":"secret1"}`)
	s.st.mu.Lock()
	s.st.st.Agents["a_2"] = &Agent{ID: "a_2", Name: "added-later", Status: StatusActive}
	s.st.st.Agents["a_1"].Pins = [2]string{"some-newer-key", ""}
	s.st.mu.Unlock()

	upload := func(pw string) (int, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", "backup.cmbak")
		fw.Write(file)
		mw.WriteField("password", pw)
		mw.Close()
		req, _ := http.NewRequest("POST", srv.URL+"/api/ui/backups/check-file", &buf)
		req.Header.Set("X-Coremon", "1")
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, err := admin.hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, body := upload("wrong"); code != 400 || !strings.Contains(body, "wrong encryption password") {
		t.Fatalf("wrong password: %d %s", code, body)
	}
	code, body := upload("secret")
	var info struct {
		Token      string `json:"token"`
		Users      int    `json:"users"`
		Systems    int    `json:"systems"`
		NewerKey   int    `json:"newer_key"`
		AddedSince int    `json:"added_since"`
	}
	json.Unmarshal([]byte(body), &info)
	if code != 200 || info.Token == "" || info.Users != 1 || info.Systems != 1 || info.NewerKey != 1 || info.AddedSince != 1 {
		t.Fatalf("check: %d %s", code, body)
	}
	s.st.mu.Lock()
	n := len(s.st.st.Users)
	s.st.mu.Unlock()
	if n != 2 {
		t.Fatal("check changed the users")
	}
	if code, body := admin.do("POST", "/api/ui/backups/restore", `{"token":"`+info.Token+`"}`); code != 200 {
		t.Fatalf("restore: %d %s", code, body)
	}
	select {
	case c := <-exited:
		if c == 0 {
			t.Error("restart must use a non-zero exit")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("master did not restart")
	}
	st, err := openStore(s.cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if st.userByName("later") != nil || st.st.Agents["a_2"] != nil || st.st.Agents["a_1"] == nil {
		t.Error("restored state is not the backup's")
	}
	if s.describe(0, backupBefore) == nil {
		t.Error("no before-restore backup")
	}
	audit, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "audit.jsonl"))
	for _, want := range []string{"backup.downloaded", "user.created", "backup.restored"} {
		if !strings.Contains(string(audit), want) {
			t.Errorf("merged audit log lacks %s", want)
		}
	}
	if code, _ := admin.do("POST", "/api/ui/backups/restore", `{"token":"`+info.Token+`"}`); code != 409 {
		t.Error("a check can be used twice")
	}
}

func TestBackupRefusesNewerAndDamaged(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	files, m, err := s.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	m.Version = "9.9.9"
	a, _ := packBackup(files, m)
	if _, err := s.prepareRestore(a, "x"); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("newer backup: %v", err)
	}
	m.Version = "0.3.25"
	files["state.dat"] = append(files["state.dat"], 'x')
	a, _ = packBackup(files, m)
	if _, err := s.prepareRestore(a, "x"); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("damaged backup: %v", err)
	}
	if _, err := s.prepareRestore([]byte("hello"), "x"); err == nil {
		t.Error("garbage accepted")
	}
}

func TestBackupHasEveryFile(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	for _, f := range backupFiles {
		p := filepath.Join(s.cfg.DataDir, f.name)
		if _, err := os.Stat(p); err != nil {
			os.WriteFile(p, []byte("x"), 0o600)
		}
	}
	files, _, err := s.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range backupFiles {
		if len(files[f.name]) == 0 {
			t.Errorf("%s is not in the backup", f.name)
		}
	}
}

func TestRestoreOnFreshInstall(t *testing.T) {
	pub, _ := keys(t)
	old := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	if _, _, err := loadOrCreateCert(old.cfg.DataDir, nil); err != nil {
		t.Fatal(err)
	}
	tok := strings.Repeat("ab", 32)
	old.rcv.f.Apps = []*rcvApp{{ID: "r1", Host: "PC1", TokenHash: tokenHash(tok), Seq: 30, Queue: []rcvMsg{{Seq: 30, At: time.Now().Unix(), Title: "old news"}}}}
	old.rep.day("a_1", "2026-12-01").Boots = 3
	files, m, err := old.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(old.rcv.f.Apps[0].Queue) != 1 {
		t.Error("the backup emptied the live queue")
	}
	archive, _ := packBackup(files, m)
	files, m, err = unpackBackup(archive)
	if err != nil {
		t.Fatal(err)
	}

	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.25")
	if _, _, err := loadOrCreateCert(s.cfg.DataDir, nil); err != nil {
		t.Fatal(err)
	}
	s.rcv.f.Apps = []*rcvApp{{ID: "other", TokenHash: "x"}}
	if err := s.restore(&preparedRestore{files: files, m: m, source: "x"}, "admin", ""); err != nil {
		t.Fatal(err)
	}
	// The master still runs for a moment: it must not write over the restored files.
	s.rcv.push(notifyMsg{Title: "late"})
	s.rep.day("a_2", "2026-12-02").Boots = 1
	s.rep.dirty = true
	s.rep.save(time.Now())

	s.rcv.f, s.rep.f, s.rcv.frozen = rcvFile{}, repFile{}, false
	s.loadReceivers()
	s.loadReports()
	if d := s.rep.f.Devices["a_1"]; d == nil || d.Days["2026-12-01"].Boots != 3 || s.rep.f.Devices["a_2"] != nil {
		t.Errorf("counters after the restore: %+v", s.rep.f.Devices)
	}
	if ca := loadCA(s.cfg.DataDir); ca == nil || caFingerprint(ca.cert) != caFingerprint(loadCA(old.cfg.DataDir).cert) {
		t.Error("the CA was not restored")
	}
	if a := s.rcv.app("r1"); a == nil || len(s.rcv.f.Apps) != 1 || len(a.Queue) != 0 || a.Seq != 30 {
		t.Fatalf("receivers after the restore: %+v", s.rcv.f.Apps)
	}

	// The PC has already seen up to 50: the next message must still arrive.
	s.rcv.push(notifyMsg{Title: "new"})
	poll := func(after string) string {
		r := httptest.NewRequest("GET", "/api/receiver/poll?wait=0&after="+after, nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		s.handleReceiverPoll(w, r)
		return w.Body.String()
	}
	if b := poll("50"); !strings.Contains(b, `"seq":51`) || !strings.Contains(b, `"new"`) {
		t.Errorf("first poll after the restore: %s", b)
	}
	if b := poll("51"); strings.Contains(b, `"new"`) {
		t.Errorf("message sent again: %s", b)
	}
}
