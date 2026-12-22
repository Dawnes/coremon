package agent

import (
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestParseCPUList(t *testing.T) {
	for in, want := range map[string]int{"0": 1, "\t2\n": 1, "0-19": 20, "0-3,6,8-9": 7, "": 0, "x": 0, "3-1": 0, "0-": 0} {
		if got := parseCPUList(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
	if cpuCount() < 1 {
		t.Error("cpuCount below 1")
	}
}

func TestParseMetrics(t *testing.T) {
	if l1, l5, l15, ok := parseLoadavg("0.52 0.31 0.20 1/123 4567\n"); !ok || l1 != 0.52 || l5 != 0.31 || l15 != 0.20 {
		t.Errorf("loadavg: %v %v %v %v", l1, l5, l15, ok)
	}
	if _, _, _, ok := parseLoadavg("garbage"); ok {
		t.Error("bad loadavg accepted")
	}
	mi := "MemTotal:       16303428 kB\nMemFree:          812344 kB\nMemAvailable:    9876544 kB\nSwapTotal:       2097148 kB\n"
	if tot, av, ok := parseMeminfo(mi); !ok || tot != 16303428*1024 || av != 9876544*1024 {
		t.Errorf("meminfo: %d %d %v", tot, av, ok)
	}
	mounts := `30 1 0:28 / / rw,relatime shared:1 - zfs rpool/data/subvol-101-disk-0 rw,xattr,posixacl
31 30 0:5 / /proc rw,nosuid - proc proc rw
32 30 0:23 / /dev/shm rw,nosuid shared:4 - tmpfs tmpfs rw
33 30 8:2 / /boot rw,relatime shared:5 - ext4 /dev/sda2 rw
34 30 8:17 / /srv/my\040data rw,relatime shared:6 master:2 - xfs /dev/sdb1 rw
35 30 8:17 /share /export/a rw,relatime shared:6 - xfs /dev/sdb1 rw
36 30 8:17 / /srv/longer/my\040data rw,relatime - xfs /dev/sdb1 rw
37 30 8:33 /b /mnt/longer rw,relatime - ext4 /dev/sdc1 rw
38 30 8:33 /a /mnt/a rw,relatime - ext4 /dev/sdc1 rw
39 30 7:3 / /snap/core/123 ro - squashfs /dev/loop3 ro
40 30 0:50 / /var/lib/docker/overlay2/x/merged rw - overlay overlay rw
41 30 8:49 / /var/lib/docker/volumes rw - ext4 /dev/sdd1 rw
42 30 0:60 / /mnt/nfs rw - nfs4 server:/export rw
43 30 8:65
`
	got := parseMounts(mounts)
	want := []string{"/ rpool/data/subvol-101-disk-0", "/boot /dev/sda2", "/mnt/a /dev/sdc1", "/srv/my data /dev/sdb1"}
	if len(got) != len(want) {
		t.Fatalf("mounts: %+v", got)
	}
	for i, m := range got {
		if m.mount+" "+m.source != want[i] {
			t.Errorf("mount %d: %+v, want %q", i, m, want[i])
		}
	}
	// btrfs: the system's own folder is /, also when the whole disk is mounted.
	btrfs := "1 0 0:30 / /mnt/top rw - btrfs /dev/sda1 rw\n2 0 0:30 /@ / rw - btrfs /dev/sda1 rw\n3 0 0:30 /@home /home rw - btrfs /dev/sda1 rw\n"
	if got := parseMounts(btrfs); len(got) != 1 || got[0].mount != "/" {
		t.Errorf("btrfs: %+v", got)
	}
	if s := unescapeMount(`/srv/my\040data\134x`); s != `/srv/my data\x` {
		t.Errorf("unescape: %q", s)
	}
}

func TestMeterQueue(t *testing.T) {
	n := 0
	m := &meter{read: func() ([]proto.DiskInfo, *proto.MetricSample) {
		n++
		return []proto.DiskInfo{{Mount: "/", Size: 10}}, &proto.MetricSample{CPUs: n}
	}}
	t0 := time.Now()
	m.measure(t0)
	m.measure(t0.Add(time.Minute))
	got, taken := m.take(t0.Add(90 * time.Second))
	if got == nil || len(got.Samples) != 2 || got.Samples[0].AgoMs != 90000 || got.Samples[1].CPUs != 2 || len(got.Disks) != 1 {
		t.Fatalf("take: %+v", got)
	}
	if again, _ := m.take(t0); again == nil || len(again.Samples) != 0 {
		t.Errorf("queue not emptied: %+v", again)
	}
	m.putBack(taken)
	m.measure(t0.Add(2 * time.Minute))
	if got, _ := m.take(t0.Add(2 * time.Minute)); len(got.Samples) != 3 || got.Samples[2].CPUs != 3 {
		t.Errorf("after put back: %+v", got.Samples)
	}
	for i := 0; i < metricKeep+10; i++ {
		m.measure(t0)
	}
	if got, _ := m.take(t0); len(got.Samples) != metricKeep {
		t.Errorf("kept %d readings", len(got.Samples))
	}
	if got, _ := (&meter{read: func() ([]proto.DiskInfo, *proto.MetricSample) { return nil, nil }}).take(t0); got != nil {
		t.Errorf("nothing measured: %+v", got)
	}
}
