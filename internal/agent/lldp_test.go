package agent

import (
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"coremon/internal/proto"
)

func tlv(kind int, v ...byte) []byte {
	return append(binary.BigEndian.AppendUint16(nil, uint16(kind<<9|len(v))), v...)
}

func lldpFrame(ttl byte, more ...[]byte) []byte {
	b := []byte{0x01, 0x80, 0xc2, 0, 0, 0x0e, 2, 0, 0, 0, 0, 1, 0x88, 0xcc}
	b = append(b, tlv(1, 4, 2, 0, 0, 0, 0, 1)...)
	b = append(b, tlv(2, append([]byte{5}, "gi1/0/7"...)...)...)
	b = append(b, tlv(3, 0, ttl)...)
	for _, m := range more {
		b = append(b, m...)
	}
	return append(b, 0, 0)
}

func TestParseLLDP(t *testing.T) {
	f := lldpFrame(120, tlv(4, []byte("Port 7")...), tlv(5, []byte("switch-x\x00")...), tlv(7, 0, 0x14, 0, 4), tlv(8, 5, 1, 192, 168, 5, 2, 2, 0, 0, 0, 1, 0))
	n, ttl, ok := parseLLDP(f)
	if !ok || ttl != 2*time.Minute || n.Chassis != "02:00:00:00:00:01" || n.Port != "gi1/0/7" || n.PortDesc != "Port 7" || n.Name != "switch-x" || n.Other || len(n.IPs) != 1 || n.IPs[0] != "192.168.5.2" {
		t.Fatalf("%+v %v %v", n, ttl, ok)
	}
	if n, _, _ := parseLLDP(lldpFrame(120, tlv(7, 0, 0x80, 0, 0x80))); !n.Other {
		t.Error("a workstation counts as a switch")
	}
	for i := range f {
		parseLLDP(f[:i])
	}
	for _, bad := range [][]byte{tlv(1, 5, 1), tlv(1, 5, 9), tlv(2, 4, 0), tlv(8, 0, 0), tlv(8, 200, 1), tlv(8, 2, 1, 1)} {
		parseLLDP(lldpFrame(1, bad))
	}
	f[12] = 8
	if _, _, ok := parseLLDP(f); ok {
		t.Error("read another protocol")
	}
}

func TestLLDPDetails(t *testing.T) {
	n, _, ok := parseLLDP(lldpFrame(120, tlv(6, []byte("Model 24\r\nversion 1.2")...), tlv(7, 0, 0x14, 0, 0x14),
		tlv(127, 0, 0x80, 0xc2, 1, 0, 42), tlv(127, append([]byte{0, 0x12, 0xbb, 10}, "SW-24"...)...), tlv(127, 0, 0x12), tlv(127, 0, 0x12, 0xbb, 10)))
	if !ok || n.Desc != "Model 24  version 1.2" || n.VLAN != 42 || n.Model != "SW-24" || len(n.Types) != 2 || n.Types[0] != "switch" || n.Types[1] != "router" {
		t.Errorf("%+v", n)
	}
}

func TestLLDPReport(t *testing.T) {
	w, now := newLLDPWatch(), time.Now()
	w.set(true)
	w.setCard("eth0", proto.CardNoLink, "", now)
	w.setCard("eth0", proto.CardListens, "", now)
	w.setCard("eth1", proto.CardOff, "", now)
	w.hear("eth0", lldpFrame(120), now)
	w.hear("eth0", lldpFrame(120), now)
	w.setCard("eth0", proto.CardListens, "", now.Add(time.Minute))
	r := w.report(now.Add(119 * time.Second))
	if len(r.Neighbors) != 1 || r.Neighbors[0].Iface != "eth0" || r.Neighbors[0].Gone || r.Neighbors[0].AgoS != 119 {
		t.Fatalf("%+v", r.Neighbors)
	}
	if len(r.Cards) != 2 || r.Cards[0].Count != 2 || r.Cards[0].SecS != 119 || r.Cards[1].State != proto.CardOff || r.Cards[1].SecS != 0 {
		t.Errorf("%+v", r.Cards)
	}
	if r := w.report(now.Add(121 * time.Second)); len(r.Neighbors) != 1 || !r.Neighbors[0].Gone {
		t.Errorf("went quiet: %+v", r.Neighbors)
	}
	w.hear("eth0", lldpFrame(120), now.Add(time.Hour))
	if r := w.report(now.Add(time.Hour)); len(r.Neighbors) != 1 || r.Neighbors[0].Gone || r.Neighbors[0].AgoS != 0 {
		t.Errorf("came back: %+v", r.Neighbors)
	}
	w.hear("eth0", lldpFrame(0), now.Add(time.Hour))
	if r := w.report(now.Add(time.Hour)); len(r.Neighbors) != 1 || !r.Neighbors[0].Gone {
		t.Errorf("after the goodbye: %+v", r.Neighbors)
	}
	if r := w.report(now.Add(26 * time.Hour)); len(r.Neighbors) != 0 {
		t.Errorf("kept too long: %+v", r.Neighbors)
	}
	w.keepCards(map[string]bool{"eth1": true})
	if r := w.report(now); len(r.Cards) != 1 {
		t.Errorf("a removed card: %+v", r.Cards)
	}
}

func TestLLDPFull(t *testing.T) {
	w, now := newLLDPWatch(), time.Now()
	w.set(true)
	for i := range maxNeighbors + 5 {
		w.hear(fmt.Sprintf("eth%d", i), lldpFrame(120), now)
	}
	if len(w.seen) != maxNeighbors {
		t.Fatalf("%d", len(w.seen))
	}
	w.hear("new", lldpFrame(120), now.Add(3*time.Minute))
	if _, ok := w.seen["new|02:00:00:00:00:01|gi1/0/7"]; !ok || len(w.seen) != maxNeighbors {
		t.Error("no room made for a new one")
	}
}

func TestLLDPOff(t *testing.T) {
	w, now := newLLDPWatch(), time.Now()
	fill := func() *proto.LLDPReport {
		w.setCard("eth0", proto.CardListens, "", now)
		w.hear("eth0", lldpFrame(120), now)
		return w.report(now)
	}
	if r := fill(); r.On || len(r.Cards)+len(r.Neighbors) != 0 {
		t.Errorf("listens before the master says so: %+v", r)
	}
	w.set(true)
	if r := fill(); !r.On || len(r.Cards) != 1 || len(r.Neighbors) != 1 {
		t.Errorf("on: %+v", r)
	}
	w.set(false)
	w.guest = true
	if r := w.report(now); r.On || r.Guest || len(r.Cards)+len(r.Neighbors) != 0 {
		t.Errorf("kept something: %+v", r)
	}
}
