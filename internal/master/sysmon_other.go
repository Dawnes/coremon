//go:build !linux

package master

import "runtime"

func readCPU() (sysRead, bool) { return sysRead{}, false }

func readMem() (rss, total, avail int64, ok bool) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.Sys), 0, 0, false
}

func fsFree(string) (free, total uint64, ok bool) { return 0, 0, false }
