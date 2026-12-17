//go:build linux

package master

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
)

func readCPU() (sysRead, bool) {
	var r sysRead
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return r, false
	}
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return r, false
	}
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		r.total += n
		if i == 3 || i == 4 { // idle and iowait
			r.idle += n
		}
	}
	b, err = os.ReadFile("/proc/self/stat")
	if err != nil {
		return r, false
	}
	s := string(b)
	if i := strings.LastIndexByte(s, ')'); i >= 0 {
		s = s[i+1:]
	}
	f = strings.Fields(s)
	if len(f) < 13 {
		return r, false
	}
	ut, _ := strconv.ParseUint(f[11], 10, 64)
	st, _ := strconv.ParseUint(f[12], 10, 64)
	r.proc = ut + st
	return r, true
}

func readMem() (rss, total, avail int64, ok bool) {
	kb := func(path string, keys ...string) map[string]int64 {
		out := map[string]int64{}
		fh, err := os.Open(path)
		if err != nil {
			return out
		}
		defer fh.Close()
		sc := bufio.NewScanner(fh)
		for sc.Scan() {
			k, v, found := strings.Cut(sc.Text(), ":")
			if !found {
				continue
			}
			for _, want := range keys {
				if k == want {
					n, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
					out[k] = n * 1024
				}
			}
		}
		return out
	}
	mi := kb("/proc/meminfo", "MemTotal", "MemAvailable")
	st := kb("/proc/self/status", "VmRSS")
	total, avail, rss = mi["MemTotal"], mi["MemAvailable"], st["VmRSS"]
	return rss, total, avail, total > 0
}

func fsFree(path string) (free, total uint64, ok bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return 0, 0, false
	}
	return st.Bavail * uint64(st.Bsize), st.Blocks * uint64(st.Bsize), true
}
