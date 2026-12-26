//go:build linux

package agent

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"syscall"
	"time"

	"coremon/internal/proto"
)

func (w *lldpWatch) loop(ctx context.Context) {
	// Guests and containers normally don't get these messages.
	if v := detectVirt(); v != "none" && v != "" && v != "unknown" {
		w.mu.Lock()
		w.guest = true
		w.mu.Unlock()
		return
	}
	open := map[string]*os.File{}
	type ended struct {
		name string
		f    *os.File
	}
	gone := make(chan ended, 64)
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		var ifs []net.Interface
		if w.isOn() {
			ifs, _ = net.Interfaces()
		} else {
			for name, f := range open {
				f.Close()
				delete(open, name)
			}
		}
		have := map[string]bool{}
		for _, i := range ifs {
			if len(i.HardwareAddr) != 6 || physOf(i.Name, 0) != i.Name || len(have) >= 32 {
				continue
			}
			have[i.Name] = true
			if i.Flags&net.FlagUp == 0 {
				w.setCard(i.Name, proto.CardOff, "", time.Now())
				continue
			}
			if open[i.Name] == nil {
				f, err := lldpSocket(i.Index, i.Name)
				if err != nil {
					w.setCard(i.Name, proto.CardError, err.Error(), time.Now())
					continue
				}
				open[i.Name] = f
				go func() {
					w.read(f, i.Name)
					f.Close()
					gone <- ended{i.Name, f}
				}()
			}
			state := proto.CardListens
			if i.Flags&net.FlagRunning == 0 {
				state = proto.CardNoLink
			}
			w.setCard(i.Name, state, "", time.Now())
		}
		w.keepCards(have)
	wait:
		for {
			select {
			case <-ctx.Done():
				for _, f := range open {
					f.Close()
				}
				return
			case e := <-gone:
				if open[e.name] == e.f {
					delete(open, e.name)
				}
			case <-w.turn:
				break wait
			case <-t.C:
				break wait
			}
		}
	}
}

func (w *lldpWatch) read(f *os.File, name string) {
	buf := make([]byte, 2048)
	for {
		n, err := f.Read(buf)
		if err != nil {
			return
		}
		w.hear(name, buf[:n], time.Now())
	}
}

func lldpSocket(index int, name string) (*os.File, error) {
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	// Ask the card for the LLDP address too: struct packet_mreq.
	req := make([]byte, 16)
	binary.NativeEndian.PutUint32(req, uint32(index))
	binary.NativeEndian.PutUint16(req[6:], 6)
	copy(req[8:], []byte{0x01, 0x80, 0xc2, 0x00, 0x00, 0x0e})
	if err = syscall.SetsockoptString(fd, syscall.SOL_PACKET, syscall.PACKET_ADD_MEMBERSHIP, string(req)); err == nil {
		err = syscall.Bind(fd, &syscall.SockaddrLinklayer{Protocol: lldpType>>8 | lldpType&0xff<<8, Ifindex: index})
	}
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), "lldp-"+name), nil
}
