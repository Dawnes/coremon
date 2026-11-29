//go:build linux

package agent

import (
	"errors"
	"io"
	"os"
	"strconv"
	"strings"

	"coremon/internal/feature/apps"
	"coremon/internal/proto"
)

func unitLog(want string) (*proto.UnitLog, error) {
	n := proto.UnitLogLines
	if apps.OpenRC() {
		// OpenRC: a crashed service; its lines from the system log.
		out, _ := run("rc-status", "--crashed")
		_, names := parseFailedUnits(out)
		u := failedUnit(want, names)
		if u == "" {
			return nil, notFailed(want)
		}
		st, _ := run("rc-service", u, "status")
		lg := lastLinesWith(tailFile("/var/log/messages", 4<<20), u, n)
		if strings.TrimSpace(lg) == "" {
			lg = "(no lines about " + u + " in /var/log/messages)"
		}
		return &proto.UnitLog{Unit: u, Status: clipHead(st), Log: clipTail(lg), Lines: n}, nil
	}
	out, err := run("systemctl", "list-units", "--state=failed", "--plain", "--no-legend", "--no-pager")
	if err != nil {
		return nil, errors.New("cannot list the failed services: " + err.Error())
	}
	_, names := parseFailedUnits(out)
	u := failedUnit(want, names)
	if u == "" {
		return nil, notFailed(want)
	}
	// systemctl status exits with 3 for a failed unit: the output counts.
	st, _ := run("systemctl", "status", "--no-pager", "--lines=0", "--", u)
	lg, _ := run("journalctl", "-u", u, "-b", "-n", strconv.Itoa(n), "--no-pager", "-o", "short-iso")
	if strings.TrimSpace(lg) == "" || strings.TrimSpace(lg) == "-- No entries --" {
		lg = "(no log lines since the last boot)"
	}
	return &proto.UnitLog{Unit: u, Status: clipHead(st), Log: clipTail(lg), Lines: n}, nil
}

// tailFile: the last max bytes of a file.
func tailFile(path string, max int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > max {
		f.Seek(fi.Size()-max, io.SeekStart)
	}
	b, _ := io.ReadAll(io.LimitReader(f, max))
	return string(b)
}
