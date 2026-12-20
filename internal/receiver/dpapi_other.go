//go:build !windows

package receiver

// The Receiver runs on Windows only; elsewhere (tests) the token is kept as is.

func protect(b []byte) ([]byte, error) { return b, nil }

func unprotect(b []byte) ([]byte, error) { return b, nil }
