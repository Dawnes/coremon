package master

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestStartText(t *testing.T) {
	for _, x := range []struct {
		last *lastRun
		want string
	}{
		{nil, "Coremon 2 started"},
		{&lastRun{"2", "a", true}, "Coremon 2 started"},
		{&lastRun{"1", "a", true}, "Coremon 2 started, updated from 1"},
		{&lastRun{"2", "b", true}, "Coremon 2 started after a reboot of the server"},
		{&lastRun{"2", "a", false}, "Coremon 2 started; it was not stopped normally before"},
		{&lastRun{"2", "b", false}, "Coremon 2 started after a reboot of the server; it was not stopped normally before"},
		{&lastRun{"2", "", true}, "Coremon 2 started"},
	} {
		if got := startText("2", "a", x.last); got != x.want {
			t.Errorf("%+v: %q, want %q", x.last, got, x.want)
		}
	}
}

func TestStartAndStopLogged(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.cfg.Listen, s.cfg.OutsideListen = "127.0.0.1:0", "127.0.0.1:0"
	lines := func() string {
		var out []string
		for _, e := range s.audit.list("", "", 50) {
			if strings.HasPrefix(e.Action, "master.") {
				out = append([]string{e.Actor + " " + e.Detail}, out...)
			}
		}
		return strings.Join(out, "\n")
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- s.Run(ctx) }()
	for i := 0; i < 100 && !s.running.Load(); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	if got := lines(); got != "master Coremon 0.3.0 started\nmaster Coremon 0.3.0 stopped" {
		t.Fatalf("log:\n%s", got)
	}
	s.logStop("", "") // once is enough
	s.logStart("")
	s.logStart("") // a crash in between
	if got := lines(); !strings.HasSuffix(got, " stopped\nmaster Coremon 0.3.0 started\nmaster Coremon 0.3.0 started; it was not stopped normally before") {
		t.Errorf("log:\n%s", got)
	}
}
