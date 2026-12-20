package main

import "testing"

func TestDrawLogo(t *testing.T) {
	for _, size := range []int{16, 20, 24, 32, 40} {
		px := drawLogo(size, nil)
		if len(px) != size*size*4 {
			t.Fatalf("%d: %d bytes", size, len(px))
		}
		if px[3] != 0 {
			t.Errorf("%d: corner is not transparent", size)
		}
		c := (size/2*size + size/2) * 4
		if px[c+3] != 255 {
			t.Errorf("%d: middle is not opaque", size)
		}
	}
	g := trayTiles["green"]
	px := drawLogo(16, &g)
	if e := (8*16 + 0) * 4; px[e+3] != 255 || px[e] != byte(g.b) {
		t.Error("the tray tile does not reach the edge in its colour")
	}
	if o := onto(px, white); o[3] != 255 {
		t.Error("onto is not opaque")
	}
}
