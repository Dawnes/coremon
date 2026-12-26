package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestParseSmart(t *testing.T) {
	h, ok := parseSmart([]byte(`{"smartctl":{"version":[7,3],"exit_status":0},"device":{"name":"/dev/sda","type":"sat"},"model_name":"WDC WD40EFRX","serial_number":"WD-1",
"user_capacity":{"blocks":1,"bytes":4000787030016},"rotation_rate":5400,"smart_status":{"passed":true},"ata_smart_attributes":{"table":[
{"id":5,"name":"Reallocated_Sector_Ct","value":200,"raw":{"value":12,"string":"12"}},
{"id":197,"name":"Current_Pending_Sector","value":200,"raw":{"value":77309411336,"string":"8 (0 18)"}},
{"id":198,"name":"Offline_Uncorrectable","value":100,"raw":{"value":0,"string":"0"}},
{"id":177,"name":"Wear_Leveling_Count","value":3,"raw":{"value":1,"string":"1"}}]},
"power_on_time":{"hours":41000},"temperature":{"current":34}}`))
	if !ok || h.Model != "WDC WD40EFRX" || h.Passed == nil || !*h.Passed || h.Replaced != 12 || h.Pending != 8 || h.Lost != 0 || h.Worn != nil || h.Temp != 34 || h.Hours != 41000 || h.Size != 4000787030016 {
		t.Errorf("hdd: %+v", h)
	}
	h, _ = parseSmart([]byte(`{"smartctl":{},"model_name":"Samsung SSD 860","rotation_rate":0,"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":177,"name":"Wear_Leveling_Count","value":7,"raw":{"value":1800,"string":"1800"}}]}}`))
	if h.Worn == nil || *h.Worn != 93 {
		t.Errorf("ssd: %+v", h)
	}
	h, _ = parseSmart([]byte(`{"smartctl":{"exit_status":8},"model_name":"KINGSTON","smart_status":{"passed":false,"nvme":{"value":4}},"nvme_smart_health_information_log":{"critical_warning":4,"percentage_used":104,"media_errors":3}}`))
	if h.Passed == nil || *h.Passed || h.Critical != 4 || *h.Worn != 104 {
		t.Errorf("nvme: %+v", h)
	}
	for _, m := range []string{"Device is in STANDBY mode, exit(2)", "Device is in SLEEP mode, exit(2)", "Device is in STANDBY_Y BY TIMER mode, exit(2)"} {
		h, ok = parseSmart([]byte(`{"smartctl":{"messages":[{"string":"` + m + `","severity":"information"}],"exit_status":2}}`))
		if !ok || !h.Asleep || h.Error != "" || h.Passed != nil {
			t.Errorf("%s: %+v", m, h)
		}
	}
	h, ok = parseSmart([]byte(`{"smartctl":{"messages":[{"string":"Smartctl open device: /dev/sdb failed: No such device","severity":"error"}],"exit_status":2}}`))
	if !ok || h.Asleep || !strings.Contains(h.Error, "No such device") {
		t.Errorf("open failed: %+v", h)
	}
	if _, ok = parseSmart([]byte(`{"smartctl":{},"scsi_model_name":"QEMU QEMU HARDDISK"}`)); ok {
		t.Error("a virtual disk was kept")
	}
	if l, ok := parseScan([]byte(`{"smartctl":{},"devices":[{"name":"/dev/sda","type":"scsi"},{"name":"/dev/bus/0","type":"megaraid,3"},{"name":"-x","type":"scsi"}]}`)); !ok || len(l) != 2 || l[1].Type != "megaraid,3" {
		t.Errorf("scan: %v %v", l, ok)
	}
	if _, ok := parseScan([]byte("/dev/sda -d scsi # /dev/sda, SCSI device")); ok {
		t.Error("an old smartctl was accepted")
	}
}

func TestParseZpool(t *testing.T) {
	ps := parseZpool(`  pool: rpool
 state: ONLINE
  scan: scrub repaired 128K in 00:05:12 with 0 errors on Sun Dec 14 00:29:13 2026
config:

	NAME                                 STATE     READ WRITE CKSUM
	rpool                                ONLINE       0     0     0
	  mirror-0                           ONLINE       0     0     0
	    nvme-eui.0025385-part3           ONLINE       0     0     0
	    nvme-eui.0025386-part3           ONLINE       0     0     0
	spares
	  sdz                                AVAIL

errors: No known data errors

  pool: tank
 state: DEGRADED
status: One or more devices could not be used because the label is missing or
	invalid.  Sufficient replicas exist for the pool to continue
	functioning in a degraded state.
action: Replace the device using 'zpool replace'.
   see: https://openzfs.github.io/openzfs-docs/msg/ZFS-8000-4J
  scan: resilver in progress since Sat Dec 26 10:00:00 2026
	1.20T scanned at 1.1G/s, 400G issued at 300M/s, 2T total
	398G resilvered, 19.53% done, 01:32:10 to go
config:

	NAME        STATE     READ WRITE CKSUM
	tank        DEGRADED     0     0     0
	  raidz1-0  DEGRADED     0     0     0
	    sda     ONLINE       0     0  1.2K
	    sdb     UNAVAIL      0     0     0  cannot open

errors: 3 data errors, use '-v' for a list
`)
	if len(ps) != 2 || ps[0].State != "ONLINE" || len(ps[0].Problems) != 0 || !strings.HasPrefix(ps[0].Note, "scrub repaired") {
		t.Fatalf("rpool: %+v", ps)
	}
	got := strings.Join(ps[1].Problems, "|")
	if ps[1].State != "DEGRADED" || got != "raidz1-0 is DEGRADED|sda has errors (read 0, write 0, checksum 1.2K)|sdb is UNAVAIL|data errors: 3 data errors, use '-v' for a list" || !strings.Contains(ps[1].Note, "19.53% done") {
		t.Errorf("tank: %q %+v", got, ps[1])
	}
	ps = parseZpool("  pool: a\n state: ONLINE\n  scan: scrub repaired 0B in 1 days 02:00:00 with 5 errors on Sun Dec 14 00:29:13 2026\nconfig:\n\nerrors: No known data errors\n")
	if len(ps) != 1 || len(ps[0].Problems) != 1 || !strings.Contains(ps[0].Problems[0], "5 errors") {
		t.Errorf("scrub: %+v", ps)
	}
	ps = mergePools(map[string]string{"rpool": "ONLINE", "usb": "SUSPENDED"}, nil, errors.New("zpool gave no answer within 20s"))
	if len(ps) != 2 || ps[1].State != "SUSPENDED" || ps[1].Note == "" {
		t.Errorf("hung: %+v", ps)
	}
}

func TestParseMdstat(t *testing.T) {
	ps := parseMdstat(`Personalities : [raid1] [raid6] [raid5]
md0 : active raid1 sdb1[1] sda1[0]
      976630336 blocks super 1.2 [2/2] [UU]
      bitmap: 1/8 pages [4KB], 65536KB chunk

md1 : active raid5 sdc1[0] sdd1[1](F) sde1[3]
      1953260544 blocks super 1.2 level 5, 512k chunk, algorithm 2 [3/2] [U_U]
      [==>..................]  recovery = 12.6% (123456/976630272) finish=127.5min speed=33440K/sec

md2 : active raid0 sdf1[0] sdg1[1]
      100 blocks 512k chunks

md3 : inactive sdh1[0](S)
      976630336 blocks super 1.2

md127 : inactive sdi[1](S) sdj[0](S)
      6306 blocks super external:imsm

unused devices: <none>
`)
	if len(ps) != 4 || len(ps[0].Problems) != 0 || len(ps[2].Problems) != 0 {
		t.Fatalf("%+v", ps)
	}
	if ps[1].State != "degraded" || strings.Join(ps[1].Problems, "|") != "sdd1 has failed|2 of 3 disks active" || ps[1].Note != "raid5, recovery at 12.6%" {
		t.Errorf("md1: %+v", ps[1])
	}
	if ps[3].State != "inactive" || len(ps[3].Problems) != 1 {
		t.Errorf("md3: %+v", ps[3])
	}
	if ps := parseMdstat("Personalities : \nunused devices: <none>\n"); len(ps) != 0 {
		t.Errorf("none: %+v", ps)
	}
}

func TestBackupsOf(t *testing.T) {
	r := backupsOf("pve1", func(path string, args ...string) ([]byte, error) {
		switch path {
		case "/storage":
			return []byte(`[{"storage":"local","active":1,"type":"dir"},{"storage":"pbs","active":1,"type":"pbs"},{"storage":"nas","active":0,"type":"nfs"},{"storage":"slow","active":1}]`), nil
		case "/storage/local/content":
			return []byte(`[{"volid":"local:backup/vzdump-lxc-100.tar.zst","vmid":100,"ctime":1000},{"vmid":100,"ctime":3000},{"vmid":200,"ctime":500},{"volid":"local:backup/odd"}]`), nil
		case "/storage/pbs/content":
			return []byte(`[{"vmid":"200","ctime":9000},{"vmid":"100","ctime":2000}]`), nil
		}
		return nil, errors.New("pvesh gave no answer within 2m0s")
	})
	if r.Error != "" || len(r.Backups) != 2 || r.Backups[0] != (proto.GuestBackup{ID: 100, At: 3000, Store: "local"}) || r.Backups[1] != (proto.GuestBackup{ID: 200, At: 9000, Store: "pbs"}) {
		t.Errorf("%+v", r)
	}
	if len(r.Stores) != 4 || r.Stores[0].Error != "" || r.Stores[2].Error != "not reachable" || r.Stores[3].Error == "" {
		t.Errorf("stores: %+v", r.Stores)
	}
}

func TestHealthWatch(t *testing.T) {
	reads := make(chan string, 10)
	w := newHealthWatch()
	w.find = func() (int, bool, int) { return 2, true, 1 }
	w.read = func(_ context.Context, kind string) proto.HealthReport { reads <- kind; return proto.HealthReport{} }
	ctx, now := context.Background(), time.Now()
	wait := func(n int) {
		t.Helper()
		for i := 0; i < 200; i++ {
			w.mu.Lock()
			ok := len(w.ready) == n
			w.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("no %d reports", n)
	}
	w.step(ctx, now)
	p, _ := w.take(now)
	if len(reads) != 0 || p.Disks != 2 || !p.Smart || p.Pools != 1 || len(p.Reports) != 0 {
		t.Fatalf("read without being asked: %+v", p)
	}
	w.ask(map[string]int64{"disks": 1, "junk": 1})
	w.step(ctx, now)
	wait(1)
	p, taken := w.take(now)
	if <-reads != "disks" || len(p.Reports) != 1 || p.Asked["disks"] != 1 || len(p.Asked) != 1 {
		t.Fatalf("%+v", p)
	}
	w.putBack(taken)
	if p, _ = w.take(now); len(p.Reports) != 1 {
		t.Error("lost after a failed poll")
	}
	w.ask(map[string]int64{"disks": 1})
	w.step(ctx, now.Add(30*time.Minute))
	if len(reads) != 0 {
		t.Error("read again within the hour")
	}
	w.ask(map[string]int64{"disks": 2})
	w.step(ctx, now.Add(31*time.Minute))
	wait(1)
	if len(reads) != 1 {
		t.Error("not read when asked again")
	}
	w.ask(nil)
	w.step(ctx, now.Add(5*time.Hour))
	if p, _ = w.take(now); len(reads) != 1 || len(p.Reports) != 0 || len(p.Asked) != 0 {
		t.Errorf("goes on after the check is gone: %+v", p)
	}
}
