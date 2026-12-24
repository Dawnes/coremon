package probe

// UPS checks through a NUT server (upsd): asks for the list of UPSes and
// reads the values of one. Read only: no sign-in, and no command that could
// change anything on the UPS.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"coremon/internal/proto"
)

const (
	MethodNUT = "nut"

	StepUPS     = "ups"     // the server answered with the values of this UPS
	StepAlarm   = "alarm"   // no battery low, replace battery or overload
	StepMains   = "mains"   // not on battery
	StepRuntime = "runtime" // the runtime is not below the limit

	NUTPort          = 3493
	NUTInterval      = 60 // seconds, also after a failed check
	NUTReadings      = 3  // on battery or a short runtime: down after this many checks in a row
	DefaultRuntime   = 15 // minutes
	MaxRuntimeLimit  = 1440
	maxUPSName       = 64
	maxUPSList       = 20
	maxNUTLines      = 2000
	maxNUTRuntimeSec = 30 * 86400
)

func ValidUPSName(n string) bool {
	if n == "" || len(n) > maxUPSName {
		return false
	}
	for _, c := range n {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func validNUT(s Service) error {
	switch {
	case s.Greeting:
		return errors.New("a UPS check does not wait for a greeting")
	case !ValidUPSName(s.UPS):
		return errors.New("choose the UPS to watch")
	case s.MinRuntime < 0 || s.MinRuntime > MaxRuntimeLimit:
		return fmt.Errorf("the runtime limit must be 1-%d minutes", MaxRuntimeLimit)
	}
	return nil
}

// NUTRetries: failed checks that are still allowed before the UPS is down.
func NUTRetries(failed string) int {
	if failed == StepMains || failed == StepRuntime {
		return NUTReadings - 1
	}
	return 0
}

type nutConn struct {
	c net.Conn
	r *bufio.Reader
}

func dialNUT(ctx context.Context, addr string, port int, timeout time.Duration) (*nutConn, time.Duration, error) {
	start := time.Now()
	c, err := dial(ctx, addr, port, timeout)
	if err != nil {
		return nil, 0, err
	}
	rtt := time.Since(start)
	c.SetDeadline(time.Now().Add(timeout))
	return &nutConn{c: c, r: bufio.NewReaderSize(c, 4096)}, rtt, nil
}

type nutError string

func (e nutError) Error() string { return string(e) }

var nutErrors = map[string]string{
	"UNKNOWN-UPS":          "the NUT server does not know this UPS",
	"DATA-STALE":           "the NUT server has no contact with the UPS",
	"DRIVER-NOT-CONNECTED": "the NUT server has no contact with the UPS",
	"ACCESS-DENIED":        "the NUT server refuses access",
}

func (n *nutConn) list(what string) ([][]string, error) {
	if _, err := n.c.Write([]byte("LIST " + what + "\n")); err != nil {
		return nil, UnwrapOp(err)
	}
	var out [][]string
	for i := 0; i < maxNUTLines; i++ {
		line, err := n.r.ReadSlice('\n')
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return nil, errors.New("connected, but no answer in time")
			}
			return nil, errors.New("connected, but this is not a NUT server")
		}
		f := nutFields(string(line))
		switch {
		case len(f) >= 2 && f[0] == "ERR":
			if msg := nutErrors[f[1]]; msg != "" {
				return nil, nutError(msg)
			}
			return nil, nutError("the NUT server refuses the request")
		case i == 0:
			if len(f) < 2 || f[0] != "BEGIN" || f[1] != "LIST" {
				return nil, errors.New("connected, but this is not a NUT server")
			}
		case len(f) >= 2 && f[0] == "END" && f[1] == "LIST":
			return out, nil
		default:
			out = append(out, f)
		}
	}
	return nil, errors.New("the NUT server sent too much")
}

func nutFields(line string) []string {
	var out []string
	var b strings.Builder
	in, quoted, esc := false, false, false
	for _, c := range strings.TrimRight(line, "\r\n") {
		switch {
		case esc:
			b.WriteRune(c)
			esc = false
		case c == '\\' && quoted:
			esc = true
		case c == '"':
			quoted, in = !quoted, true
		case c == ' ' && !quoted:
			if in {
				out = append(out, b.String())
				b.Reset()
				in = false
			}
		default:
			b.WriteRune(c)
			in = true
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}

func (n *nutConn) read(ups string) (*proto.UPSInfo, error) {
	rows, err := n.list("VAR " + ups)
	if err != nil {
		return nil, err
	}
	u := &proto.UPSInfo{}
	for _, f := range rows {
		if len(f) < 4 || f[0] != "VAR" {
			continue
		}
		switch f[2] {
		case "ups.status":
			u.Status = f[3]
		case "battery.charge":
			u.Charge = nutNumber(f[3], 100)
		case "battery.runtime":
			u.Runtime = nutNumber(f[3], maxNUTRuntimeSec)
		case "ups.load":
			u.Load = nutNumber(f[3], 1000)
		}
	}
	if u.Status == "" {
		return nil, nutError("the NUT server reports no status for this UPS")
	}
	return u, nil
}

func nutNumber(s string, top float64) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || !(v >= 0 && v <= top) {
		return nil
	}
	return &v
}

func ListUPS(ctx context.Context, addr string, port int, timeout time.Duration) ([]proto.UPSItem, error) {
	ip, err := Resolve(ctx, addr, timeout)
	if err != nil {
		return nil, err
	}
	n, _, err := dialNUT(ctx, ip.String(), port, timeout)
	if err != nil {
		return nil, err
	}
	defer n.c.Close()
	rows, err := n.list("UPS")
	if err != nil {
		return nil, err
	}
	out := []proto.UPSItem{}
	for _, f := range rows {
		if len(f) < 2 || f[0] != "UPS" || !ValidUPSName(f[1]) || len(out) == maxUPSList {
			continue
		}
		it := proto.UPSItem{Name: f[1]}
		if len(f) > 2 {
			it.Desc = f[2]
		}
		u, err := n.read(it.Name)
		var ne nutError
		switch {
		case err == nil:
			it.Info = u
		case errors.As(err, &ne):
			it.Error = err.Error()
		default:
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

var upsWords = []struct{ flag, text string }{
	{"OL", "on mains power"}, {"OB", "on battery"}, {"LB", "battery low"}, {"RB", "replace battery"}, {"OVER", "overloaded"},
	{"FSD", "shutting down"}, {"CHRG", "charging"}, {"DISCHRG", "discharging"}, {"BYPASS", "bypass"}, {"CAL", "calibrating"},
	{"OFF", "off"}, {"TRIM", "lowering the voltage"}, {"BOOST", "raising the voltage"},
}

func upsHas(status, flag string) bool {
	for _, f := range strings.Fields(status) {
		if f == flag {
			return true
		}
	}
	return false
}

func UPSText(u *proto.UPSInfo) string {
	var parts []string
	for _, w := range upsWords {
		if upsHas(u.Status, w.flag) {
			parts = append(parts, w.text)
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "unknown status")
	}
	parts[0] = strings.ToUpper(parts[0][:1]) + parts[0][1:]
	if u.Charge != nil {
		parts = append(parts, fmt.Sprintf("charge %.0f%%", *u.Charge))
	}
	if u.Runtime != nil {
		parts = append(parts, "runtime "+runtimeText(*u.Runtime))
	}
	if u.Load != nil {
		parts = append(parts, fmt.Sprintf("load %.0f%%", *u.Load))
	}
	return strings.Join(parts, " · ")
}

func runtimeText(sec float64) string { return fmt.Sprintf("%d min", int(sec/60)) }

func judgeUPS(u *proto.UPSInfo, minRuntime int) (failed string, err error) {
	for _, x := range []struct{ flag, text string }{
		{"LB", "the battery is low"}, {"FSD", "the UPS is shutting down"}, {"OVER", "the UPS is overloaded"}, {"RB", "the battery must be replaced"}} {
		if upsHas(u.Status, x.flag) {
			return StepAlarm, errors.New(x.text)
		}
	}
	if upsHas(u.Status, "OB") {
		msg := "on battery"
		if u.Runtime != nil {
			msg += ", " + runtimeText(*u.Runtime) + " left"
		}
		return StepMains, errors.New(msg)
	}
	if minRuntime > 0 && u.Runtime != nil && *u.Runtime < float64(minRuntime*60) {
		return StepRuntime, fmt.Errorf("the runtime is %s, less than %d min", runtimeText(*u.Runtime), minRuntime)
	}
	return "", nil
}

func checkNUT(ctx context.Context, addr string, s Service, timeout time.Duration) Outcome {
	n, rtt, err := dialNUT(ctx, addr, s.Port, timeout)
	if err != nil {
		return Outcome{Failed: StepConnect, Err: err}
	}
	defer n.c.Close()
	u, err := n.read(s.UPS)
	if err != nil {
		return Outcome{RTT: rtt, Failed: StepUPS, Err: err}
	}
	o := Outcome{RTT: rtt, Detail: UPSText(u), UPS: u}
	o.Failed, o.Err = judgeUPS(u, s.MinRuntime)
	return o
}
