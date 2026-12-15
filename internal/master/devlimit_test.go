package master

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
	"coremon/internal/seal"
)

func TestDeviceLimit(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now().Unix()
	s.st.mu.Lock()
	for i := 0; i < maxAgentDevices; i++ {
		id := fmt.Sprintf("a_%016x", i)
		s.st.st.Agents[id] = &Agent{ID: id, Name: id, Status: StatusActive, LastSeen: now}
	}
	s.st.st.Tokens[sha256hex("tok1")] = &EnrollToken{Hash: sha256hex("tok1"), Prefix: "tok1", Expires: now + 3600}
	s.st.st.Tokens[sha256hex("tok2")] = &EnrollToken{Hash: sha256hex("tok2"), Prefix: "tok2", Expires: now + 3600}
	s.st.mu.Unlock()
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	key := seal.AgentKey(k.Public().(ed25519.PublicKey))

	for i, tok := range []string{"tok1", "tok2", "tok1"} {
		_, err := s.enrollCore(proto.EnrollRequest{Token: tok, Facts: proto.Facts{Hostname: "extra"}}, fmt.Sprintf("10.9.0.%d", i+1), key)
		var ae *apiError
		if !errors.As(err, &ae) || ae.code != http.StatusConflict || !strings.Contains(ae.msg, "device limit") {
			t.Fatalf("enroll %d past the limit: %v", i, err)
		}
	}
	s.st.mu.Lock()
	n, kept := len(s.st.st.Agents), s.st.st.Tokens[sha256hex("tok1")] != nil
	s.st.mu.Unlock()
	if n != maxAgentDevices || !kept {
		t.Fatalf("agents %d, token kept %v", n, kept)
	}
	// One line for the first refusal; the other two are counted for later.
	if e := s.audit.list("", "", 5); len(e) == 0 || e[0].Action != "enroll.limit" || (len(e) > 1 && e[1].Action == "enroll.limit") {
		t.Fatalf("audit: %+v", e)
	}
	if got := s.limitLog.flush(time.Now().Add(limitLogWindow + time.Second)); got != 2 {
		t.Fatalf("counted refusals: %d, want 2", got)
	}

	reg, conn := s.deviceCounts(now)
	if reg != maxAgentDevices || conn != maxAgentDevices {
		t.Errorf("counts: %d registered, %d connected", reg, conn)
	}
}

func TestSpread(t *testing.T) {
	for n, want := range map[int]time.Duration{0: 0, 1: 0, 2: time.Second, 2000: 30 * time.Second, 5000: 30 * time.Second} {
		if got := spreadFor(n); got != want {
			t.Errorf("spreadFor(%d) = %s, want %s", n, got, want)
		}
	}
	if got := spreadFor(1001); got < 15*time.Second || got > 16*time.Second {
		t.Errorf("spreadFor(1001) = %s, want about 15.5 s", got)
	}

	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now().Unix()
	var list []spreadJob
	s.st.mu.Lock()
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("a_%016x", i)
		a := &Agent{ID: id, Name: id, Status: StatusActive, LastSeen: now}
		s.st.st.Agents[id] = a
		list = append(list, spreadJob{a, &Job{Type: proto.CmdAction, Feature: "updates", Action: "check", Actor: "test"}})
	}
	jobs := s.enqueueSpread(list)
	first := s.takeCommands("a_0000000000000000")
	last := s.takeCommands("a_0000000000000002")
	s.st.mu.Unlock()
	if len(first) != 1 || len(last) != 0 || jobs[2].NotBefore == 0 {
		t.Fatalf("first device gets it at once, the last one later: %d %d %+v", len(first), len(last), jobs[2])
	}
	time.Sleep(time.Until(time.UnixMilli(jobs[2].NotBefore)) + 50*time.Millisecond)
	s.st.mu.Lock()
	last = s.takeCommands("a_0000000000000002")
	s.st.mu.Unlock()
	if len(last) != 1 {
		t.Fatalf("spread job not handed out after its time")
	}

	var b burst
	t0 := time.Now()
	if b.at(t0) != t0 || !b.at(t0.Add(10*time.Millisecond)).Equal(t0.Add(time.Second)) {
		t.Error("burst: first at once, second after 1 s")
	}
	if b.at(t0.Add(5*time.Second)) != t0.Add(5*time.Second) {
		t.Error("burst ends after a 2 s pause")
	}
}
