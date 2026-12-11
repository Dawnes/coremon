//go:build !linux

package agent

func takeRunLock() error { return nil }

func runState() (on bool, pid int, since int64) { return false, 0, 0 }
