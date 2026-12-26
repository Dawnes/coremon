//go:build linux

package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"coremon/internal/proto"
)

// A container sees the disks, pools and arrays of its host in /sys and
// /proc, but not their device files.
func hasDev(name string) bool {
	_, err := os.Stat("/dev/" + name)
	return err == nil
}

func findHealth() (disks int, smart bool, pools int) {
	list, _ := os.ReadDir("/sys/block")
	for _, e := range list {
		n := e.Name()
		if !strings.HasPrefix(n, "sd") && !strings.HasPrefix(n, "nvme") && !strings.HasPrefix(n, "hd") {
			continue
		}
		vendor, _ := os.ReadFile("/sys/block/" + n + "/device/vendor")
		model, _ := os.ReadFile("/sys/block/" + n + "/device/model")
		if hasDev(n) && !virtualDisk(string(vendor)+" "+string(model)) {
			disks++
		}
	}
	_, err := exec.LookPath("smartctl")
	return disks, err == nil, len(zfsStates()) + len(localArrays())
}

func zfsStates() map[string]string {
	out := map[string]string{}
	if !hasDev("zfs") {
		return out
	}
	files, _ := filepath.Glob("/proc/spl/kstat/zfs/*/state")
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil {
			out[filepath.Base(filepath.Dir(f))] = strings.TrimSpace(string(b))
		}
	}
	return out
}

func localArrays() []proto.PoolHealth {
	b, _ := os.ReadFile("/proc/mdstat")
	var out []proto.PoolHealth
	for _, p := range parseMdstat(string(b)) {
		if hasDev(p.Name) {
			out = append(out, p)
		}
	}
	return out
}

func readPools(ctx context.Context) proto.HealthReport {
	r := proto.HealthReport{Pools: []proto.PoolHealth{}}
	if states := zfsStates(); len(states) > 0 {
		out, err := toolOutput(ctx, poolWait, "zpool", "status")
		r.Pools = mergePools(states, parseZpool(string(out)), err)
	}
	r.Pools = append(r.Pools, localArrays()...)
	if len(r.Pools) > healthMax {
		r.Pools = r.Pools[:healthMax]
	}
	return r
}
