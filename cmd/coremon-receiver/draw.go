package main

// The Coremon logo and the tray icons, drawn in code at any size: a rounded
// tile with three lines and a dot (the favicon of the website).

import "math"

type rgb struct{ r, g, b float64 }

func hexRGB(v uint32) rgb {
	return rgb{float64(v >> 16 & 0xff), float64(v >> 8 & 0xff), float64(v & 0xff)}
}

var (
	logoTile  = hexRGB(0x0b1020)
	gradFrom  = hexRGB(0x22d3ee)
	gradTo    = hexRGB(0xa78bfa)
	white     = hexRGB(0xffffff)
	headerBG  = hexRGB(0x111827)
	trayTiles = map[string]rgb{
		"grey":  hexRGB(0x6b7280),
		"green": hexRGB(0x16a34a),
		"amber": hexRGB(0xf59e0b),
		"red":   hexRGB(0xdc2626),
	}
)

type logoShape struct {
	inset, radius, width float64
	lines                [3][4]float64
	dot                  [3]float64
}

// The website's favicon; the tray version is bolder to read at 16 pixels.
var (
	logoShapeFull = logoShape{4, 16, 6, [3][4]float64{{18, 22, 46, 22}, {18, 32, 38, 32}, {18, 42, 30, 42}}, [3]float64{46, 42, 6}}
	logoShapeTray = logoShape{0, 14, 8.5, [3][4]float64{{16, 20, 48, 20}, {16, 32, 40, 32}, {16, 44, 28, 44}}, [3]float64{46, 44, 8}}
)

func segDist(px, py, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	t := ((px-x1)*dx + (py-y1)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(x1+t*dx), py-(y1+t*dy))
}

func (s logoShape) inTile(x, y float64) bool {
	lo, hi := s.inset, 64-s.inset
	if x < lo || y < lo || x > hi || y > hi {
		return false
	}
	cx := math.Max(lo+s.radius, math.Min(hi-s.radius, x))
	cy := math.Max(lo+s.radius, math.Min(hi-s.radius, y))
	return math.Hypot(x-cx, y-cy) <= s.radius
}

func (s logoShape) inMark(x, y float64) bool {
	for _, l := range s.lines {
		if segDist(x, y, l[0], l[1], l[2], l[3]) <= s.width/2 {
			return true
		}
	}
	return math.Hypot(x-s.dot[0], y-s.dot[1]) <= s.dot[2]
}

// drawLogo returns size×size pixels, top-down, as BGRA with straight alpha.
// With tile nil it is the website's logo (dark tile, gradient marks); else a
// tile in that colour with white marks.
func drawLogo(size int, tile *rgb) []byte {
	shape, tc := logoShapeFull, logoTile
	if tile != nil {
		shape, tc = logoShapeTray, *tile
	}
	const ss = 4
	out := make([]byte, size*size*4)
	k := 64 / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b float64
			n := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) * k
					y := (float64(py) + (float64(sy)+0.5)/ss) * k
					if !shape.inTile(x, y) {
						continue
					}
					c := tc
					if shape.inMark(x, y) {
						c = white
						if tile == nil {
							t := (x + y) / 128
							c = rgb{gradFrom.r + (gradTo.r-gradFrom.r)*t, gradFrom.g + (gradTo.g-gradFrom.g)*t, gradFrom.b + (gradTo.b-gradFrom.b)*t}
						}
					}
					r, g, b = r+c.r, g+c.g, b+c.b
					n++
				}
			}
			if n == 0 {
				continue
			}
			i := (py*size + px) * 4
			out[i], out[i+1], out[i+2] = byte(b/float64(n)+0.5), byte(g/float64(n)+0.5), byte(r/float64(n)+0.5)
			out[i+3] = byte(float64(n)*255/(ss*ss) + 0.5)
		}
	}
	return out
}

// onto lays BGRA pixels over a solid background and returns opaque BGRX pixels.
func onto(px []byte, bg rgb) []byte {
	out := make([]byte, len(px))
	for i := 0; i < len(px); i += 4 {
		a := float64(px[i+3]) / 255
		out[i] = byte(float64(px[i])*a + bg.b*(1-a) + 0.5)
		out[i+1] = byte(float64(px[i+1])*a + bg.g*(1-a) + 0.5)
		out[i+2] = byte(float64(px[i+2])*a + bg.r*(1-a) + 0.5)
		out[i+3] = 255
	}
	return out
}
