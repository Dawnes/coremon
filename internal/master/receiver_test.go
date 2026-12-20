package master

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"coremon/internal/receiver"
)

func receiverMaster(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	pub, _ := keys(t)
	s := testServer(t, pub, "", "0.3.196")
	cert, _, err := loadOrCreateCert(s.cfg.DataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(s.routes())
	ts.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	ts.StartTLS()
	t.Cleanup(ts.Close)
	return s, ts
}

func receiverCode(t *testing.T, s *Server) (string, int) {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleReceiverCode(w, httptest.NewRequest("POST", "/api/ui/receivers/code", nil))
	var out struct {
		Code string `json:"code"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	return out.Code, w.Code
}

func TestReceiverCodeCancel(t *testing.T) {
	s, ts := receiverMaster(t)
	code, _ := receiverCode(t, s)
	w := httptest.NewRecorder()
	s.handleReceiverCodeCancel(w, httptest.NewRequest("POST", "/api/ui/receivers/code/cancel", nil))
	if w.Code != 200 {
		t.Fatalf("cancel: %d", w.Code)
	}
	if _, err := receiver.Pair(context.Background(), ts.URL, code, "PC1", `HOME\me`, "0.1.0"); err == nil || !strings.Contains(err.Error(), "no pairing code") {
		t.Fatalf("cancelled code: %v", err)
	}
	for in, want := range map[string]string{
		"https://192.168.5.108:8443": "192.168.5.108",
		"https://coremon.lan":        "coremon.lan",
		"https://coremon.lan:443":    "coremon.lan",
		"https://proxy.lan:9443":     "proxy.lan:9443",
		"https://[fd00::1]:8443":     "fd00::1",
	} {
		if got := receiverShowAddress(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestReceiverPairAndPoll(t *testing.T) {
	old := receiverPollWait
	receiverPollWait = 2 * time.Second
	defer func() { receiverPollWait = old }()
	s, ts := receiverMaster(t)
	ctx := context.Background()

	if _, err := receiver.Pair(ctx, ts.URL, "ABCD-EFGH-JKLM", "PC1", `HOME\me`, "0.1.0"); err == nil || !strings.Contains(err.Error(), "no pairing code") {
		t.Fatalf("pairing without a code: %v", err)
	}
	code, st := receiverCode(t, s)
	if st != 200 || len(code) != 14 {
		t.Fatalf("code %q (%d)", code, st)
	}
	if _, err := receiver.Pair(ctx, ts.URL, "ABCD-EFGH-JKLN", "PC1", `HOME\me`, "0.1.0"); err == nil || !strings.Contains(err.Error(), "wrong") {
		t.Fatalf("wrong code: %v", err)
	}
	p, err := receiver.Pair(ctx, strings.TrimPrefix(ts.URL, "https://"), strings.ToLower(code), "PC1", `HOME\me`, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := receiver.Pair(ctx, ts.URL, code, "PC2", `HOME\me`, "0.1.0"); err == nil {
		t.Fatal("a pairing code worked twice")
	}
	if n := s.rcv.count(); n != 1 {
		t.Fatalf("%d apps paired", n)
	}

	hc, err := receiver.Client(p.CA, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	s.rcv.push(notifyMsg{Title: "web is down", Body: "No contact.", Prio: 5, At: time.Now().Unix(), Click: "https://cm/#/device/a1"})
	res, err := receiver.Poll(ctx, hc, p, 0, false, "PC1", "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	msgs := res.Msgs
	if len(msgs) != 1 || msgs[0].Level != "red" || msgs[0].Title != "web is down" {
		t.Fatalf("poll: %v %+v", err, msgs)
	}

	// A waiting poll is answered as soon as a message comes in.
	done := make(chan []receiver.Msg)
	go func() {
		r, _ := receiver.Poll(ctx, hc, p, msgs[0].Seq, false, "PC1", "0.1.0")
		if r == nil {
			r = &receiver.PollResult{}
		}
		done <- r.Msgs
	}()
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	s.rcv.push(notifyMsg{Title: "updates", Prio: 3})
	got := <-done
	if len(got) != 1 || got[0].Level != "amber" || time.Since(start) > time.Second {
		t.Fatalf("woken poll: %+v after %v", got, time.Since(start))
	}
	s.rcv.mu.Lock()
	a := s.rcv.f.Apps[0]
	if len(a.Queue) != 1 || a.Host != "PC1" || a.User != `HOME\me` || a.Version != "0.1.0" {
		t.Fatalf("app %+v", a)
	}
	s.rcv.mu.Unlock()

	start = time.Now()
	if r, err := receiver.Poll(ctx, hc, p, got[0].Seq, true, "PC1", "0.1.0"); err != nil || len(r.Msgs) != 0 || time.Since(start) > time.Second {
		t.Fatalf("quick poll: %v after %v", err, time.Since(start))
	}

	w := httptest.NewRecorder()
	s.handleReceiverRemove(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"`+p.ID+`"}`)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if _, err := receiver.Poll(ctx, hc, p, 0, false, "PC1", "0.1.0"); err != receiver.ErrUnpaired {
		t.Fatalf("poll after remove: %v", err)
	}
}

// A machine in the middle shows its own CA; the proof it passes on then does not match.
func TestReceiverPairIntercepted(t *testing.T) {
	s, ts := receiverMaster(t)
	code, _ := receiverCode(t, s)
	fwd := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	var mitm *httptest.Server
	mitm = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/receiver/hello" {
			caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: mitm.Certificate().Raw})
			json.NewEncoder(w).Encode(map[string]string{"ca": string(caPEM)})
			return
		}
		body, _ := io.ReadAll(r.Body)
		resp, err := fwd.Post(ts.URL+r.URL.Path, "application/json", bytes.NewReader(body))
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	}))
	defer mitm.Close()
	if _, err := receiver.Pair(context.Background(), mitm.URL, code, "PC1", "me", "0.1.0"); err == nil || !strings.Contains(err.Error(), "intercepted") {
		t.Fatalf("intercepted pairing: %v", err)
	}
	if s.rcv.count() != 0 {
		t.Fatal("an intercepted pairing was accepted")
	}
}

func TestReceiverLimit(t *testing.T) {
	s, _ := receiverMaster(t)
	for i := 0; i < maxReceivers; i++ {
		s.rcv.f.Apps = append(s.rcv.f.Apps, &rcvApp{ID: randHex(4), TokenHash: "x"})
	}
	if _, st := receiverCode(t, s); st != http.StatusConflict {
		t.Fatalf("code with 10 apps paired: %d", st)
	}
	if n := s.rcv.push(notifyMsg{Title: "x"}); n != maxReceivers {
		t.Fatalf("pushed to %d", n)
	}
	for _, a := range s.rcv.f.Apps {
		for i := 0; i < receiverQueueMax+5; i++ {
			a.Queue = append(a.Queue, rcvMsg{At: time.Now().Unix()})
		}
		a.prune(time.Now())
		if len(a.Queue) != receiverQueueMax {
			t.Fatalf("queue %d", len(a.Queue))
		}
	}
}
