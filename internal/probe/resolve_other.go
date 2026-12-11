//go:build !linux

package probe

func v6DefaultRoute() bool { return true }
