//go:build !linux

package master

func neighReachableOS(string) bool { return false }
