package probe

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeNUT answers LIST UPS and LIST VAR like upsd, and records what it is asked.
func fakeNUT(t *testing.T, vars map[string]string) (port int, asked func() string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	log := make(chan string, 100)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				sc := bufio.NewScanner(c)
				for sc.Scan() {
					l := sc.Text()
					log <- l
					switch {
					case l == "LIST UPS":
						fmt.Fprint(c, "BEGIN LIST UPS\nUPS apc \"Back \\\"UPS\\\" 700\"\nUPS old \"\"\nEND LIST UPS\n")
					case l == "LIST VAR apc":
						fmt.Fprint(c, "BEGIN LIST VAR apc\n")
						for k, v := range vars {
							fmt.Fprintf(c, "VAR apc %s \"%s\"\n", k, v)
						}
						fmt.Fprint(c, "END LIST VAR apc\n")
					case l == "LIST VAR old":
						fmt.Fprint(c, "ERR DATA-STALE\n")
					default:
						fmt.Fprint(c, "ERR UNKNOWN-UPS\n")
					}
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, func() string {
		var out []string
		for {
			select {
			case l := <-log:
				out = append(out, l)
			default:
				return strings.Join(out, "|")
			}
		}
	}
}

func TestNUTCheck(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		status, runtime string
		limit           int
		failed          string
		retries         int
		text            string
	}{
		{"OL CHRG", "1800", 15, "", 0, "On mains power · charging · charge 97% · runtime 30 min · load 12%"},
		{"OL", "899", 15, StepRuntime, 2, ""},
		{"OL", "899", 0, "", 0, ""},
		{"OB DISCHRG", "1800", 15, StepMains, 2, ""},
		{"OB LB", "60", 15, StepAlarm, 0, ""},
		{"OL RB", "1800", 15, StepAlarm, 0, ""},
		{"OL OVER", "1800", 15, StepAlarm, 0, ""},
		{"OL", "nonsense", 15, "", 0, "On mains power · charge 97% · load 12%"},
	} {
		port, asked := fakeNUT(t, map[string]string{"ups.status": c.status, "battery.charge": "97", "battery.runtime": c.runtime, "ups.load": "12.0", "ups.model": "x"})
		s := Service{Method: MethodNUT, Port: port, UPS: "apc", MinRuntime: c.limit}
		if err := Validate(s); err != nil {
			t.Fatal(err)
		}
		o := Check(ctx, "127.0.0.1", s, time.Second)
		if o.Failed != c.failed || (o.Err != nil) != (c.failed != "") || o.UPS == nil {
			t.Errorf("%s, runtime %s, limit %d: failed %q, %v", c.status, c.runtime, c.limit, o.Failed, o.Err)
		}
		if c.failed != "" && (!KnownStep(o.Failed) || NUTRetries(o.Failed) != c.retries) {
			t.Errorf("%s: retries %d", c.status, NUTRetries(o.Failed))
		}
		if c.text != "" && o.Detail != c.text {
			t.Errorf("text %q", o.Detail)
		}
		if got := asked(); got != "LIST VAR apc" {
			t.Errorf("sent to the server: %q", got)
		}
	}
}

func TestNUTList(t *testing.T) {
	ctx := context.Background()
	port, asked := fakeNUT(t, map[string]string{"ups.status": "OL", "battery.runtime": "600"})
	l, err := ListUPS(ctx, "127.0.0.1", port, time.Second)
	if err != nil || len(l) != 2 || l[0].Name != "apc" || l[0].Desc != `Back "UPS" 700` || l[0].Info == nil || *l[0].Info.Runtime != 600 ||
		l[1].Info != nil || !strings.Contains(l[1].Error, "no contact with the UPS") {
		t.Fatalf("%+v %v", l, err)
	}
	if got := asked(); got != "LIST UPS|LIST VAR apc|LIST VAR old" {
		t.Errorf("sent to the server: %q", got)
	}
	if o := Check(ctx, "127.0.0.1", Service{Method: MethodNUT, Port: port, UPS: "gone"}, time.Second); o.Failed != StepUPS || o.Err == nil {
		t.Errorf("unknown UPS: %+v", o)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			fmt.Fprint(c, "SSH-2.0-x\r\n")
			time.Sleep(200 * time.Millisecond)
			c.Close()
		}
	}()
	if _, err := ListUPS(ctx, "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, time.Second); err == nil || !strings.Contains(err.Error(), "not a NUT server") {
		t.Errorf("another service: %v", err)
	}
	for _, n := range []string{"", "a b", "a\nFSD a", strings.Repeat("a", 65)} {
		if Validate(Service{Method: MethodNUT, Port: port, UPS: n}) == nil {
			t.Errorf("name %q accepted", n)
		}
	}
}
