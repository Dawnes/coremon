package agent

// Disk health, pools and guest backups. A poll only tells how many disks and
// pools there are; the rest is read when the master asks for it, because an
// admin added the check. Nothing here changes anything on the device.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"coremon/internal/proto"
)

const (
	healthTick  = 10 * time.Second
	healthFind  = 5 * time.Minute
	smartWait   = 60 * time.Second
	poolWait    = 20 * time.Second
	backupsWait = 2 * time.Minute
	healthMax   = 256 // disks, pools or storages in one report
)

var readEvery = map[string]time.Duration{
	proto.HealthDisks:   time.Hour,
	proto.HealthPools:   5 * time.Minute,
	proto.HealthBackups: time.Hour,
}

type healthWatch struct {
	mu      sync.Mutex
	asked   map[string]int64
	next    map[string]time.Time
	busy    map[string]bool
	ready   map[string]healthResult
	found   proto.HealthPoll
	foundAt time.Time
	kick    chan struct{}
	find    func() (disks int, smart bool, pools int)
	read    func(ctx context.Context, kind string) proto.HealthReport
}

type healthResult struct {
	r  proto.HealthReport
	at time.Time
}

func newHealthWatch() *healthWatch {
	return &healthWatch{asked: map[string]int64{}, next: map[string]time.Time{}, busy: map[string]bool{}, ready: map[string]healthResult{},
		kick: make(chan struct{}, 1), find: findHealth, read: readHealth}
}

func (w *healthWatch) loop(ctx context.Context) {
	t := time.NewTicker(healthTick)
	defer t.Stop()
	for {
		w.step(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-w.kick:
		}
	}
}

func (w *healthWatch) step(ctx context.Context, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for kind := range w.asked {
		if w.busy[kind] || now.Before(w.next[kind]) {
			continue
		}
		w.busy[kind], w.next[kind] = true, now.Add(readEvery[kind])
		go func(asked int64) {
			r := w.read(ctx, kind)
			r.Kind = kind
			w.mu.Lock()
			defer w.mu.Unlock()
			w.busy[kind] = false
			if _, on := w.asked[kind]; on && ctx.Err() == nil {
				w.ready[kind] = healthResult{r, time.Now()}
			}
			if w.asked[kind] != asked {
				w.next[kind] = time.Time{} // asked again meanwhile
			}
		}(w.asked[kind])
	}
}

func (w *healthWatch) ask(want map[string]int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for kind := range w.asked {
		if _, on := want[kind]; !on {
			delete(w.asked, kind)
			delete(w.next, kind)
			delete(w.ready, kind)
		}
	}
	for kind, at := range want {
		if old, on := w.asked[kind]; readEvery[kind] > 0 && (!on || old != at) {
			w.asked[kind], w.next[kind] = at, time.Time{}
			select {
			case w.kick <- struct{}{}:
			default:
			}
		}
	}
}

func (w *healthWatch) take(now time.Time) (*proto.HealthPoll, map[string]healthResult) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.foundAt.IsZero() || now.Sub(w.foundAt) >= healthFind {
		w.found.Disks, w.found.Smart, w.found.Pools = w.find()
		w.foundAt = now
	}
	p := w.found
	p.Asked = maps.Clone(w.asked)
	taken := w.ready
	w.ready = map[string]healthResult{}
	for _, x := range taken {
		r := x.r
		r.AgoMs = max(now.Sub(x.at).Milliseconds(), 0)
		p.Reports = append(p.Reports, r)
	}
	return &p, taken
}

func (w *healthWatch) putBack(taken map[string]healthResult) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for kind, x := range taken {
		if _, newer := w.ready[kind]; !newer {
			w.ready[kind] = x
		}
	}
}

func readHealth(ctx context.Context, kind string) proto.HealthReport {
	switch kind {
	case proto.HealthDisks:
		return readDisks(ctx)
	case proto.HealthPools:
		return readPools(ctx)
	}
	return readBackups(ctx)
}

// A command on a disk or pool that hangs cannot always be killed. It is then
// left alone, and not started again while it is still there.
var stuck struct {
	mu  sync.Mutex
	cmd map[string]bool
}

func toolOutput(ctx context.Context, wait time.Duration, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	stuck.mu.Lock()
	if stuck.cmd[key] {
		stuck.mu.Unlock()
		return nil, errors.New(name + " still hangs since an earlier check")
	}
	if stuck.cmd == nil {
		stuck.cmd = map[string]bool{}
	}
	stuck.cmd[key] = true
	stuck.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, wait)
	type result struct {
		out []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		defer cancel()
		var out, errOut bytes.Buffer
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &out, &errOut, 2*time.Second
		err := cmd.Run()
		if msg := strings.TrimSpace(errOut.String()); err != nil && msg != "" {
			err = errors.New(name + ": " + clipText(msg, 300))
		}
		stuck.mu.Lock()
		delete(stuck.cmd, key)
		stuck.mu.Unlock()
		done <- result{out.Bytes(), err}
	}()
	select {
	case r := <-done:
		if ctx.Err() == context.DeadlineExceeded {
			return nil, errors.New(name + " gave no answer within " + wait.String())
		}
		return r.out, r.err
	case <-time.After(wait + 5*time.Second):
		return nil, errors.New(name + " gave no answer within " + wait.String())
	}
}

// ---- disks ----

func readDisks(ctx context.Context) proto.HealthReport {
	r := proto.HealthReport{Disks: []proto.DiskHealth{}}
	if _, err := exec.LookPath("smartctl"); err != nil {
		r.Error = "the package smartmontools is not installed on this device"
		return r
	}
	out, err := toolOutput(ctx, smartWait, "smartctl", "--scan", "-j")
	list, ok := parseScan(out)
	if !ok {
		r.Error = "smartmontools 7 or newer is needed"
		if err != nil && len(out) == 0 {
			r.Error = err.Error()
		}
		return r
	}
	for _, d := range list {
		if len(r.Disks) == healthMax {
			break
		}
		// Exit codes are bits about the disk; the answer itself tells more.
		out, err := toolOutput(ctx, smartWait, "smartctl", "-j", "-n", "standby", "-i", "-H", "-A", "-d", d.Type, d.Name)
		h, keep := parseSmart(out)
		if !keep {
			continue
		}
		h.Name = d.Name
		if _, n, has := strings.Cut(d.Type, ","); has {
			h.Name += " disk " + n
		}
		if len(out) == 0 && err != nil {
			h.Error = err.Error()
		}
		r.Disks = append(r.Disks, h)
	}
	return r
}

type scanDev struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

func parseScan(out []byte) ([]scanDev, bool) {
	var v struct {
		Smartctl *struct{} `json:"smartctl"`
		Devices  []scanDev `json:"devices"`
	}
	if json.Unmarshal(out, &v) != nil || v.Smartctl == nil {
		return nil, false
	}
	var list []scanDev
	for _, d := range v.Devices {
		if strings.HasPrefix(d.Name, "/dev/") && d.Type != "" {
			list = append(list, d)
		}
	}
	return list, true
}

type smartAttr struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Value int    `json:"value"`
	Raw   struct {
		Value  int64  `json:"value"`
		String string `json:"string"`
	} `json:"raw"`
}

// Some disks pack more into the raw number than the count shown as text.
func (a *smartAttr) count() int64 {
	n, digits := int64(0), 0
	for _, c := range a.Raw.String {
		if c < '0' || c > '9' || digits == 15 {
			break
		}
		n, digits = n*10+int64(c-'0'), digits+1
	}
	if digits > 0 {
		return n
	}
	return max(a.Raw.Value, 0)
}

var lifeLeft = map[string]bool{"SSD_Life_Left": true, "Media_Wearout_Indicator": true, "Percent_Lifetime_Remain": true,
	"Percent_Life_Remaining": true, "Remaining_Lifetime_Perc": true, "Wear_Leveling_Count": true}

func virtualDisk(name string) bool {
	name = strings.ToUpper(name)
	for _, v := range []string{"QEMU", "VMWARE", "VBOX", "VIRTUAL"} {
		if strings.Contains(name, v) {
			return true
		}
	}
	return false
}

// parseSmart: false for a virtual disk.
func parseSmart(out []byte) (h proto.DiskHealth, keep bool) {
	var v struct {
		Smartctl struct {
			Messages []struct {
				String   string `json:"string"`
				Severity string `json:"severity"`
			} `json:"messages"`
		} `json:"smartctl"`
		Model    string `json:"model_name"`
		SCSI     string `json:"scsi_model_name"`
		Serial   string `json:"serial_number"`
		Capacity struct {
			Bytes uint64 `json:"bytes"`
		} `json:"user_capacity"`
		Status *struct {
			Passed bool `json:"passed"`
		} `json:"smart_status"`
		Temp struct {
			Current int `json:"current"`
		} `json:"temperature"`
		Power struct {
			Hours int64 `json:"hours"`
		} `json:"power_on_time"`
		Endurance *struct {
			Current int `json:"current_percent"`
		} `json:"endurance_used"`
		SCSIWorn *int  `json:"scsi_percentage_used_endurance_indicator"`
		Defects  int64 `json:"scsi_grown_defect_list"`
		Rotation *int  `json:"rotation_rate"`
		ATA      struct {
			Table []smartAttr `json:"table"`
		} `json:"ata_smart_attributes"`
		NVMe *struct {
			Critical int `json:"critical_warning"`
			Used     int `json:"percentage_used"`
		} `json:"nvme_smart_health_information_log"`
	}
	if json.Unmarshal(out, &v) != nil {
		h.Error = "unexpected answer from smartctl"
		return h, true
	}
	h.Model, h.Serial, h.Size = v.Model, v.Serial, v.Capacity.Bytes
	if h.Model == "" {
		h.Model = v.SCSI
	}
	if virtualDisk(h.Model) {
		return h, false
	}
	if v.Status != nil {
		h.Passed = &v.Status.Passed
	}
	h.Temp, h.Hours, h.Replaced = v.Temp.Current, v.Power.Hours, max(v.Defects, 0)
	for i := range v.ATA.Table {
		a := &v.ATA.Table[i]
		switch a.ID {
		case 5:
			h.Replaced = a.count()
		case 197:
			h.Pending = a.count()
		case 198:
			h.Lost = a.count()
		}
		if v.Rotation != nil && *v.Rotation == 0 && lifeLeft[a.Name] && a.Value >= 0 && a.Value <= 100 {
			w := 100 - a.Value
			h.Worn = &w
		}
	}
	if v.NVMe != nil {
		h.Critical, h.Worn = v.NVMe.Critical, &v.NVMe.Used
	}
	if v.SCSIWorn != nil {
		h.Worn = v.SCSIWorn
	}
	if v.Endurance != nil {
		h.Worn = &v.Endurance.Current
	}
	if h.Passed == nil && len(v.ATA.Table) == 0 && v.NVMe == nil {
		for _, m := range v.Smartctl.Messages {
			if strings.HasPrefix(m.String, "Device is in STANDBY") || strings.HasPrefix(m.String, "Device is in SLEEP") {
				h.Asleep, h.Error = true, ""
				return h, true
			}
			if m.Severity == "error" && h.Error == "" {
				h.Error = clipText(strings.TrimSpace(m.String), 200)
			}
		}
	}
	return h, true
}

// ---- ZFS pools and software RAID ----

func parseZpool(status string) []proto.PoolHealth {
	var out []proto.PoolHealth
	var p *proto.PoolHealth
	section := ""
	bad := func(s string) {
		if len(p.Problems) < 20 {
			p.Problems = append(p.Problems, s)
		}
	}
	for _, line := range strings.Split(status, "\n") {
		text := strings.TrimSpace(line)
		if !strings.HasPrefix(line, "\t") {
			k, v, ok := strings.Cut(text, ":")
			if ok && !strings.Contains(k, " ") {
				section, text = k, strings.TrimSpace(v)
				switch k {
				case "pool":
					out = append(out, proto.PoolHealth{Name: text, Kind: "zfs"})
					p = &out[len(out)-1]
				case "state":
					if p != nil {
						p.State = text
					}
				case "scan":
					if p != nil {
						p.Note = text
						if i := strings.Index(text, " with "); i >= 0 && strings.HasPrefix(text, "scrub") {
							if n, _, _ := strings.Cut(text[i+6:], " "); n != "0" {
								bad("the last scrub found " + n + " errors it could not repair")
							}
						}
					}
				case "errors":
					if p != nil && text != "" && text != "No known data errors" {
						bad("data errors: " + text)
					}
				}
			}
			continue
		}
		if p == nil {
			continue
		}
		if section == "scan" && strings.Contains(text, "% done") {
			p.Note += ", " + text
		}
		f := strings.Fields(text)
		if section != "config" || len(f) < 2 || f[0] == "NAME" {
			continue
		}
		switch f[1] {
		case "ONLINE", "AVAIL", "INUSE":
		default:
			if f[0] != p.Name {
				bad(f[0] + " is " + f[1])
			}
		}
		if len(f) >= 5 && (f[2] != "0" || f[3] != "0" || f[4] != "0") {
			bad(f[0] + " has errors (read " + f[2] + ", write " + f[3] + ", checksum " + f[4] + ")")
		}
	}
	return out
}

// mergePools: the kernel knows the state of every pool, also when zpool hangs.
func mergePools(states map[string]string, pools []proto.PoolHealth, err error) []proto.PoolHealth {
	have := map[string]bool{}
	for _, p := range pools {
		have[p.Name] = true
	}
	for name, state := range states {
		if !have[name] {
			p := proto.PoolHealth{Name: name, Kind: "zfs", State: state}
			if err != nil {
				p.Note = err.Error()
			}
			pools = append(pools, p)
		}
	}
	sort.Slice(pools, func(i, j int) bool { return pools[i].Name < pools[j].Name })
	return pools
}
func parseMdstat(s string) []proto.PoolHealth {
	var out []proto.PoolHealth
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		name, rest, ok := strings.Cut(line, " : ")
		if !ok || !strings.HasPrefix(name, "md") {
			continue
		}
		p := proto.PoolHealth{Name: strings.TrimSpace(name), Kind: "raid", State: "active"}
		f := strings.Fields(rest)
		var more []string
		for _, l := range lines[i+1:] {
			if strings.TrimSpace(l) == "" || !strings.HasPrefix(l, " ") {
				break
			}
			more = append(more, strings.TrimSpace(l))
		}
		body := strings.Join(more, " ")
		if len(f) > 0 && f[0] == "inactive" {
			if strings.Contains(body, "external:") {
				continue // the container of a firmware RAID, not an array
			}
			p.State = "inactive"
			p.Problems = append(p.Problems, "the array is not active")
		}
		for _, x := range f {
			if strings.HasPrefix(x, "raid") || x == "linear" {
				p.Note = x
			}
			if strings.Contains(x, "(F)") {
				d, _, _ := strings.Cut(x, "[")
				p.Problems = append(p.Problems, d+" has failed")
			}
		}
		for _, x := range strings.Fields(body) {
			// [2/1]: two disks wanted, one there
			want, have, ok := strings.Cut(strings.Trim(x, "[]"), "/")
			if ok && strings.HasPrefix(x, "[") && allDigits(want) && allDigits(have) && want != have && p.State == "active" {
				p.State = "degraded"
				p.Problems = append(p.Problems, have+" of "+want+" disks active")
			}
		}
		for _, w := range []string{"recovery", "resync", "reshape", "check"} {
			if _, v, ok := strings.Cut(body, w+" ="); ok {
				if f := strings.Fields(v); len(f) > 0 {
					p.Note = strings.TrimPrefix(p.Note+", "+w+" at "+f[0], ", ")
				}
			}
		}
		out = append(out, p)
	}
	return out
}

func allDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// ---- backups of the Proxmox guests ----

func readBackups(ctx context.Context) proto.HealthReport {
	node, _ := os.Hostname()
	node, _, _ = strings.Cut(node, ".")
	return backupsOf(node, func(path string, args ...string) ([]byte, error) {
		return toolOutput(ctx, backupsWait, "pvesh", append([]string{"get", "/nodes/" + node + path, "--output-format", "json"}, args...)...)
	})
}

func backupsOf(node string, get func(path string, args ...string) ([]byte, error)) proto.HealthReport {
	r := proto.HealthReport{}
	out, err := get("/storage", "--content", "backup", "--enabled", "1")
	if err != nil {
		r.Error = err.Error()
		return r
	}
	var stores []struct {
		Name   string `json:"storage"`
		Active int    `json:"active"`
	}
	if json.Unmarshal(out, &stores) != nil {
		r.Error = "unexpected answer from pvesh"
		return r
	}
	newest := map[int]proto.GuestBackup{}
	for _, s := range stores {
		if len(r.Stores) == healthMax {
			break
		}
		st := proto.BackupStore{Name: s.Name}
		if s.Active != 1 {
			st.Error = "not reachable"
		} else if out, err := get("/storage/"+s.Name+"/content", "--content", "backup"); err != nil {
			st.Error = err.Error()
		} else {
			var files []struct {
				VMID  json.RawMessage `json:"vmid"` // a number or a text, depending on the storage
				CTime int64           `json:"ctime"`
			}
			if json.Unmarshal(out, &files) != nil {
				st.Error = "unexpected answer from pvesh"
			}
			for _, f := range files {
				var id int
				if json.Unmarshal([]byte(strings.Trim(string(f.VMID), `"`)), &id) == nil && id > 0 && f.CTime > newest[id].At {
					newest[id] = proto.GuestBackup{ID: id, At: f.CTime, Store: s.Name}
				}
			}
		}
		r.Stores = append(r.Stores, st)
	}
	for _, b := range newest {
		r.Backups = append(r.Backups, b)
	}
	sort.Slice(r.Backups, func(i, j int) bool { return r.Backups[i].ID < r.Backups[j].ID })
	return r
}
