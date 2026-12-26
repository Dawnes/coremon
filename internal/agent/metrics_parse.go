package agent

import (
	"bufio"
	"sort"
	"strconv"
	"strings"
	"time"
)

func parseLoadavg(s string) (l1, l5, l15 float64, ok bool) {
	f := strings.Fields(s)
	if len(f) < 3 {
		return 0, 0, 0, false
	}
	var err1, err2, err3 error
	l1, err1 = strconv.ParseFloat(f[0], 64)
	l5, err2 = strconv.ParseFloat(f[1], 64)
	l15, err3 = strconv.ParseFloat(f[2], 64)
	return l1, l5, l15, err1 == nil && err2 == nil && err3 == nil
}

// parseCPUStat reads the CPU time of a cgroup from its cpu.stat.
func parseCPUStat(s string) (time.Duration, bool) {
	for _, line := range strings.Split(s, "\n") {
		if v, ok := strings.CutPrefix(line, "usage_usec "); ok {
			us, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return time.Duration(us) * time.Microsecond, err == nil
		}
	}
	return 0, false
}

func isContainer(virt string) bool {
	switch virt {
	case "lxc", "lxc-libvirt", "systemd-nspawn", "docker", "podman", "container-other":
		return true
	}
	return false
}

// ownCPU turns the CPU time a container has used so far into a percentage
// of its cores.
type ownCPU struct {
	used time.Duration
	at   time.Time
}

func (o *ownCPU) next(used time.Duration, at time.Time, cpus int) (float64, bool) {
	was := *o
	o.used, o.at = used, at
	span := at.Sub(was.at)
	if was.at.IsZero() || span <= 0 || used < was.used || cpus < 1 {
		return 0, false
	}
	return min(float64(used-was.used)/float64(span)/float64(cpus)*100, 100), true
}

func parseMeminfo(s string) (total, avail uint64, ok bool) {
	var haveT, haveA bool
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		v, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			total, haveT = v*1024, true
		case "MemAvailable:":
			avail, haveA = v*1024, true
		}
	}
	return total, avail, haveT && haveA && total > 0
}

var localFS = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "zfs": true, "f2fs": true,
	"jfs": true, "reiserfs": true, "vfat": true, "exfat": true, "ntfs": true, "ntfs3": true, "fuseblk": true,
}

type mountEntry struct {
	source, mount, fs string
	whole             bool // the whole filesystem, not a folder of it
}

// better: which mount stands for a filesystem that is mounted more than once.
func (e mountEntry) better(old mountEntry) bool {
	if (e.mount == "/") != (old.mount == "/") {
		return e.mount == "/"
	}
	if e.whole != old.whole {
		return e.whole
	}
	return len(e.mount) < len(old.mount)
}

// parseMounts reads /proc/self/mountinfo: one mount per filesystem.
func parseMounts(s string) []mountEntry {
	bySrc := map[string]mountEntry{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		mnt, dev, found := strings.Cut(sc.Text(), " - ")
		f, d := strings.Fields(mnt), strings.Fields(dev)
		if !found || len(f) < 6 || len(d) < 2 || !localFS[d[0]] {
			continue
		}
		e := mountEntry{source: unescapeMount(d[1]), mount: unescapeMount(f[4]), fs: d[0], whole: f[3] == "/"}
		if strings.HasPrefix(e.mount, "/snap/") || strings.HasPrefix(e.mount, "/var/lib/docker/") || strings.HasPrefix(e.mount, "/run/") {
			continue
		}
		if old, seen := bySrc[e.source]; !seen || e.better(old) {
			bySrc[e.source] = e
		}
	}
	out := make([]mountEntry, 0, len(bySrc))
	for _, e := range bySrc {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].mount < out[j].mount })
	return out
}

func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
