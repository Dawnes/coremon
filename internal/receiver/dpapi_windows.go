package receiver

import (
	"errors"
	"syscall"
	"unsafe"
)

var (
	crypt32            = syscall.NewLazyDLL("crypt32.dll")
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procProtectData    = crypt32.NewProc("CryptProtectData")
	procUnprotectData  = crypt32.NewProc("CryptUnprotectData")
	procLocalFree      = kernel32.NewProc("LocalFree")
	errProtectFailed   = errors.New("cannot protect the token")
	errUnprotectFailed = errors.New("cannot read the token")
)

type dataBlob struct {
	n    uint32
	data *byte
}

func blobOf(b []byte) *dataBlob {
	if len(b) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{n: uint32(len(b)), data: &b[0]}
}

func (d *dataBlob) bytes() []byte {
	out := make([]byte, d.n)
	copy(out, unsafe.Slice(d.data, d.n))
	procLocalFree.Call(uintptr(unsafe.Pointer(d.data)))
	return out
}

const cryptUIForbidden = 1

func protect(b []byte) ([]byte, error) {
	var out dataBlob
	r, _, _ := procProtectData.Call(uintptr(unsafe.Pointer(blobOf(b))), 0, 0, 0, 0, cryptUIForbidden, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, errProtectFailed
	}
	return out.bytes(), nil
}

func unprotect(b []byte) ([]byte, error) {
	var out dataBlob
	r, _, _ := procUnprotectData.Call(uintptr(unsafe.Pointer(blobOf(b))), 0, 0, 0, 0, cryptUIForbidden, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, errUnprotectFailed
	}
	return out.bytes(), nil
}
