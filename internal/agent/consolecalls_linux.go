package agent

// Kernel functions a console line runs without. They are not needed to look
// at a device, and could give a line back what ConsoleExec took away: new
// namespaces (with rights of their own), other processes' files and memory,
// and the parts of the kernel where most ways out have been found.

import (
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Every architecture a program on the device can have: a 64-bit kernel also
// runs 32-bit programs, with their own numbers.
type consoleArch struct {
	audit  uint32
	clone  uint32
	getpid uint32
	deny   []uint32
}

var consoleArches = []consoleArch{
	{0xC000003E, 56, 39, []uint32{ // amd64
		101, 155, 165, 166, 248, 249, 250, // ptrace, pivot_root, mount, umount2, add_key, request_key, keyctl
		272, 298, 304, 308, 310, 311, 321, 323}}, // unshare, perf_event_open, open_by_handle_at, setns, process_vm_readv/writev, bpf, userfaultfd
	{0xC00000B7, 220, 172, []uint32{ // arm64
		117, 41, 40, 39, 217, 218, 219,
		97, 241, 265, 268, 270, 271, 280, 282}},
	{0x40000003, 120, 20, []uint32{ // 386; 22 is the old umount
		26, 217, 21, 52, 22, 286, 287, 288,
		310, 336, 342, 346, 347, 348, 357, 374}},
	{0x40000028, 120, 20, []uint32{ // arm
		26, 218, 21, 52, 309, 310, 311,
		337, 364, 371, 375, 376, 377, 386, 388}},
}

// The same number everywhere: open_tree, move_mount, fsopen, fsconfig,
// fsmount, fspick, pidfd_getfd, mount_setattr, open_tree_attr.
var consoleDenyNew = []uint32{428, 429, 430, 431, 432, 433, 438, 442, 467}

// io_uring and clone3 answer "does not exist", so programs use the older
// way. clone3 hides its flags from a filter.
var consoleDenyAbsent = []uint32{425, 426, 427, 435}

// CLONE_NEWNS, NEWCGROUP, NEWUTS, NEWIPC, NEWUSER and NEWNET. Not NEWPID:
// ConsoleExec starts the line with it, and without NEWUSER it takes a right
// the line does not have.
const consoleCloneFlags = 0x00020000 | 0x02000000 | 0x04000000 | 0x08000000 | 0x10000000 | 0x40000000

const (
	consoleAllow = 0x7fff0000
	consoleAsk   = 0x7fc00000 // SECCOMP_RET_USER_NOTIF
)

func consoleFilter(getpid uint32) []syscall.SockFilter {
	const (
		load, jeq, jge, jset, ret = 0x20, 0x15, 0x35, 0x45, 0x06
		atNr, atArch, atArg0      = 0, 4, 16
		allow, errno              = consoleAllow, 0x00050000
	)
	op := func(code uint16, k uint32, jt, jf uint8) syscall.SockFilter {
		return syscall.SockFilter{Code: code, Jt: jt, Jf: jf, K: k}
	}
	deny := func(p []syscall.SockFilter, nrs []uint32, e syscall.Errno) []syscall.SockFilter {
		for _, n := range nrs {
			p = append(p, op(jeq, n, 0, 1), op(ret, errno|uint32(e), 0, 0))
		}
		return p
	}
	prog := []syscall.SockFilter{op(load, atArch, 0, 0)}
	for _, a := range consoleArches {
		b := []syscall.SockFilter{op(load, atNr, 0, 0)}
		if a.audit == 0xC000003E { // x32 programs: other numbers under the amd64 name
			b = append(b, op(jge, 0x40000000, 0, 1), op(ret, errno|uint32(syscall.ENOSYS), 0, 0))
		}
		b = deny(b, a.deny, syscall.EPERM)
		b = deny(b, consoleDenyNew, syscall.EPERM)
		b = deny(b, consoleDenyAbsent, syscall.ENOSYS)
		b = append(b, op(jeq, a.getpid, 0, 1), op(ret, getpid, 0, 0))
		b = append(b, op(jeq, a.clone, 0, 3), op(load, atArg0, 0, 0), op(jset, consoleCloneFlags, 0, 1),
			op(ret, errno|uint32(syscall.EPERM), 0, 0), op(ret, allow, 0, 0))
		prog = append(append(prog, op(jeq, a.audit, 0, uint8(len(b)))), b...)
	}
	return append(prog, op(ret, errno|uint32(syscall.EPERM), 0, 0))
}

// consoleLimitCalls also hands the line's getpid calls to the process at
// the other end of sock, where the kernel can do that (Linux 5.0, and no
// other such listener around us).
func consoleLimitCalls(sock int) error {
	const prSetSeccomp, modeFilter = 22, 2
	const setFilter, newListener = 1, 1 << 3
	nr := map[string]uintptr{"amd64": 317, "arm64": 277}[runtime.GOARCH]
	f := consoleFilter(consoleAsk)
	p := syscall.SockFprog{Len: uint16(len(f)), Filter: &f[0]}
	if nr != 0 {
		// From the filter on, a getpid of this thread waits until the other
		// side has the listener. So nothing of Go may run before it is sent:
		// all is ready beforehand, and there is no garbage collection.
		debug.SetGCPercent(-1)
		rights, data := syscall.UnixRights(0), []byte{0}
		at := (*int32)(unsafe.Pointer(&rights[syscall.CmsgLen(0)]))
		iov := syscall.Iovec{Base: &data[0], Len: 1}
		msg := syscall.Msghdr{Iov: &iov, Iovlen: 1, Control: &rights[0]}
		msg.SetControllen(len(rights))
		fd, _, e := syscall.RawSyscall(nr, setFilter, newListener, uintptr(unsafe.Pointer(&p)))
		if e == 0 {
			*at = int32(fd)
			_, _, e = syscall.RawSyscall(syscall.SYS_SENDMSG, uintptr(sock), uintptr(unsafe.Pointer(&msg)), 0)
			syscall.RawSyscall(syscall.SYS_CLOSE, fd, 0, 0) // not sent: getpid fails, nothing waits
			runtime.KeepAlive(rights)
			if e != 0 {
				return e
			}
			return nil
		}
	}
	f = consoleFilter(consoleAllow)
	p.Filter = &f[0]
	if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prSetSeccomp, modeFilter, uintptr(unsafe.Pointer(&p))); e != 0 {
		return e
	}
	return nil
}

// consolePids tells a line's processes their number. In the line's own
// process namespace that is another one than in /proc, and ps stops when it
// cannot find itself there: ps gets the number /proc has.
func consolePids(sock int) {
	oob := make([]byte, 64)
	_, n, _, _, err := syscall.Recvmsg(sock, make([]byte, 1), oob, syscall.MSG_CMSG_CLOEXEC)
	syscall.Close(sock)
	if err != nil || n == 0 {
		return // no listener
	}
	m, err := syscall.ParseSocketControlMessage(oob[:n])
	if err != nil || len(m) == 0 {
		return
	}
	fds, err := syscall.ParseUnixRights(&m[0])
	if err != nil || len(fds) == 0 {
		return
	}
	fd := uintptr(fds[0])
	const recv, send = 0xc0502100, 0xc0182101
	for {
		var ask struct {
			id         uint64
			pid, flags uint32
			data       [64]byte
		}
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, recv, uintptr(unsafe.Pointer(&ask))); e == syscall.EINTR || e == syscall.ENOENT {
			continue // asked by a process that has ended
		} else if e != 0 {
			syscall.Close(int(fd))
			return
		}
		b, _ := os.ReadFile("/proc/" + strconv.Itoa(int(ask.pid)) + "/status")
		answer := struct {
			id         uint64
			val        int64
			err, flags int32
		}{id: ask.id, val: consolePid(string(b))}
		syscall.Syscall(syscall.SYS_IOCTL, fd, send, uintptr(unsafe.Pointer(&answer)))
	}
}
func consolePid(status string) int64 {
	name, outer, own := "", "", ""
	for _, l := range strings.Split(status, "\n") {
		k, v, _ := strings.Cut(l, ":")
		f := strings.Fields(v)
		if len(f) == 0 {
			continue
		}
		switch k {
		case "Name":
			name = f[0]
		case "Tgid":
			outer = f[0]
		case "NStgid":
			own = f[len(f)-1]
		}
	}
	if name == "ps" {
		own = outer
	}
	n, _ := strconv.ParseInt(own, 10, 64)
	return n
}

// consoleLimitReach puts the line in a Landlock domain (Linux 5.13): it then
// cannot look through /proc/<pid>/root or fd of any process outside the
// line, where the device's own /dev still is. A domain needs a rule: it may
// not make device files.
func consoleLimitReach() error {
	const createRuleset, restrictSelf = 444, 446
	const makeChar, makeBlock = 1 << 6, 1 << 11
	attr := struct{ fs uint64 }{makeChar | makeBlock}
	fd, _, e := syscall.RawSyscall(createRuleset, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if e != 0 {
		return e
	}
	defer syscall.Close(int(fd))
	if _, _, e := syscall.RawSyscall(restrictSelf, fd, 0, 0); e != 0 {
		return e
	}
	return nil
}
