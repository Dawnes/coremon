//go:build !linux

package agent

// Development builds only: no single-instance lock.
func takeRunLock() error { return nil }

func runState() (on bool, pid int, since int64) { return false, 0, 0 }
