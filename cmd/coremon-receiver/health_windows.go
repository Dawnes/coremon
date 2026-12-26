package main

import (
	"time"
	"unsafe"

	"coremon/internal/receiver"
)

// The health bar, the main window's layout and the Messages window.

type barText struct {
	s    string
	font uintptr
	c    rgb
	r    rect
}

type barPart struct {
	c rgb
	r rect
}

// mainLayout is where everything is on the main window, in pixels.
type mainLayout struct {
	box                              rect
	texts                            []barText
	bar                              []barPart
	addrY, pcY, dndY, updY, btnY, ch int
}

var (
	ink       = hexRGB(0x1f2937)
	greyInk   = hexRGB(0x6b7280)
	kindColor = map[string]rgb{"red": hexRGB(0xb91c1c), "amber": hexRGB(0xb45309), "unr": hexRGB(0x4f46e5), "maint": hexRGB(0x2563eb),
		"violet": hexRGB(0x6d28d9), "ink": ink, "grey": greyInk}
	factGlyph = map[string]string{"updates": "\uE896", "reboot": "\uE72C", "net": "\uE774"}
)

func (a *app) layout(w *win, v mainView, update bool) *mainLayout {
	hdc := call(pGetDC, w.hwnd)
	defer call(pReleaseDC, w.hwnd, hdc)
	l := &mainLayout{}
	x0, x1 := a.s(34), a.s(426)
	x, y := x0, a.s(166)
	put := func(s string, font uintptr, c rgb, h int) {
		n := int(a.textWidth(hdc, s, font)) + 2
		l.texts = append(l.texts, barText{s, font, c, rect{int32(x), int32(y), int32(min(x+n, x1)), int32(y + a.s(h))}})
		x += n
	}
	seg := func(n, total int, c rgb, from *int) {
		if n == 0 {
			return
		}
		l.bar = append(l.bar, barPart{c, rect{int32(x0 + (x1-x0)**from/total), int32(y), int32(x0 + (x1-x0)*(*from+n)/total), int32(y + a.s(8))}})
		*from += n
	}
	if h := v.health; h == nil {
		put("Not available", a.big, greyInk, 24)
		y += a.s(30)
		from := 0
		seg(1, 1, hexRGB(0xd1d5db), &from)
		y += a.s(14)
	} else {
		put(receiver.HealthHead(*h), a.big, ink, 24)
		x += a.s(12)
		for _, p := range receiver.HealthNotes(*h) {
			if x > x0 && x+int(a.textWidth(hdc, p.Text, a.semi)) > x1 {
				x, y = x0, y+a.s(22)
			}
			put(p.Text, a.semi, kindColor[p.Kind], 24)
			x += a.s(12)
		}
		y += a.s(30)
		from := 0
		for _, p := range []struct {
			n int
			c uint32
		}{{h.OK, 0x16a34a}, {h.Attention, 0xf59e0b}, {h.Problem + h.Down, 0xdc2626}, {h.Unreachable, 0x818cf8}, {h.Maint, 0x60a5fa}, {h.Unknown, 0x9ca3af}} {
			seg(p.n, max(h.Total, 1), hexRGB(p.c), &from)
		}
		if h.Total == 0 {
			seg(1, 1, hexRGB(0xd1d5db), &from)
		}
		for i := range l.bar[:max(len(l.bar)-1, 0)] {
			l.bar[i].r.r = max(l.bar[i].r.r-int32(a.s(3)), l.bar[i].r.l+int32(a.s(3)))
		}
		x, y = x0, y+a.s(14)
		for _, f := range receiver.HealthFacts(*h) {
			n := a.s(18)
			for _, p := range f.Parts {
				n += int(a.textWidth(hdc, p.Text, a.semi)) + a.s(8)
			}
			if x > x0 && x+n-a.s(8) > x1 {
				x, y = x0, y+a.s(20)
			}
			put(factGlyph[f.Icon], a.glyphSm, hexRGB(0x9ca3af), 20)
			x = x + a.s(5)
			for _, p := range f.Parts {
				font := a.semi
				if p.Kind == "grey" || p.Kind == "ink" {
					font = a.font
				}
				put(p.Text, font, kindColor[p.Kind], 20)
				x += a.s(6)
			}
			x += a.s(8)
		}
	}
	y += a.s(28)
	l.box = rect{int32(a.s(20)), int32(a.s(158)), int32(a.s(440)), int32(y)}
	next := func(h int) int {
		at := y
		y += a.s(h)
		return at
	}
	y += a.s(10)
	l.addrY, l.pcY = next(24), next(24)
	if v.dnd != "" {
		l.dndY = next(24)
	}
	if update {
		y += a.s(4)
		l.updY = next(30)
	}
	y += a.s(12)
	l.btnY = next(30)
	l.ch = y + a.s(16)
	return l
}

func (a *app) drawBar(hdc uintptr, l *mainLayout) {
	roundBox(hdc, l.box, hexRGB(0xf9fafb), hexRGB(0xe5e7eb), a.s(12))
	for _, p := range l.bar {
		roundBox(hdc, p.r, p.c, p.c, a.s(4))
	}
	for _, t := range l.texts {
		a.text(hdc, t.s, t.font, t.c, t.r, 0)
	}
}

// place moves the main window's controls to the layout and gives the window
// its height; its lower edge stays where it is.
func (a *app) place(w *win, l *mainLayout) {
	w.lay = l
	move := func(id, y int) {
		var r rect
		call(pGetWindowRect, w.ctrl[id], uintptr(unsafe.Pointer(&r)))
		pt := point{r.l, r.t}
		call(pScreenToClient, w.hwnd, uintptr(unsafe.Pointer(&pt)))
		call(pSetWindowPos, w.ctrl[id], 0, uintptr(pt.x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
	}
	for _, id := range []int{idOpen, idSettings, idDND, idOK} {
		move(id, l.btnY)
	}
	move(idUpd, l.updY+a.s(5))
	move(idInstall, l.updY)
	r := rect{0, 0, int32(w.cw), int32(l.ch)}
	call(pAdjustWindowRectEx, uintptr(unsafe.Pointer(&r)), winStyle, 0, wsExControlParnt)
	var cur, wa rect
	call(pGetWindowRect, w.hwnd, uintptr(unsafe.Pointer(&cur)))
	h := r.b - r.t
	if cur.b-cur.t == h {
		return
	}
	call(pSystemParametersInfo, 0x30, 0, uintptr(unsafe.Pointer(&wa)), 0)
	y := cur.b - h
	if cur.t >= wa.t && y < wa.t {
		y = wa.t
	}
	call(pSetWindowPos, w.hwnd, 0, uintptr(cur.l), uintptr(y), uintptr(r.r-r.l), uintptr(h), swpNoZOrder|swpNoActivate)
}

// ---- Do Not Disturb ----

func (a *app) showDND() {
	if w := a.find("dnd"); w != nil {
		a.fillStatus(w)
		a.show(w, 0)
		return
	}
	w := a.newWin("dnd", "Do Not Disturb", 460, 248, true)
	w.sub = "Do Not Disturb"
	a.ctl(w, idPauseHour, "BUTTON", "1 hour", wsTabStop, 0, 34, 144, 96, 26, a.font)
	a.ctl(w, idPauseDay, "BUTTON", "Until tomorrow", wsTabStop, 0, 136, 144, 120, 26, a.font)
	a.ctl(w, idResume, "BUTTON", "Turn off", wsTabStop, 0, 262, 144, 90, 26, a.font)
	ok := a.ctl(w, idOK, "BUTTON", "Close", wsTabStop|bsDefPush, 0, 340, 202, 100, 30, a.font)
	a.fillStatus(w)
	a.show(w, ok)
}

func (a *app) drawDND(hdc uintptr) {
	v := a.mainView()
	c, head, sub := dndOff, "Off", "Stops pop-ups, sound and blinking for a while"
	if v.dnd != "" {
		c, head, sub = dndOn, "On until "+v.dnd, "No pop-ups, sound or blinking"
	}
	roundBox(hdc, a.r(20, 84, 440, 184), c[0], c[1], a.s(12))
	a.text(hdc, "\uE708", a.glyph, hexRGB(0x4c1d95), a.r(32, 92, 50, 116), dtCenter)
	a.text(hdc, head, a.bold, hexRGB(0x4c1d95), a.r(56, 92, 430, 116), 0)
	a.text(hdc, sub, a.font, hexRGB(0x6d28d9), a.r(34, 116, 430, 138), 0)
}

// ---- Messages ----

const msgRowH = 28

func (a *app) showMsgs() {
	if w := a.find("msgs"); w != nil {
		a.fillMsgs(w)
		a.show(w, 0)
		return
	}
	w := a.newWin("msgs", "Messages", 460, 424, true)
	list := a.ctl(w, idList, "LISTBOX", "", lbsNotify|lbsOwnerDraw|lbsHasStrings|lbsNoIntegral|wsBorder|wsVScroll|wsTabStop, 0, 20, 82, 420, 10*msgRowH+2, a.font)
	sendMsg(list, lbSetItemHeight, 0, uintptr(a.s(msgRowH)))
	a.ctl(w, idHint, "STATIC", "No messages yet.", ssNoPrefix, 0, 20, 86, 420, 22, a.font)
	a.ctl(w, idDismiss, "BUTTON", "Dismiss all", wsTabStop, 0, 20, 378, 110, 30, a.font)
	ok := a.ctl(w, idOK, "BUTTON", "Close", wsTabStop|bsDefPush, 0, 340, 378, 100, 30, a.font)
	a.fillMsgs(w)
	a.show(w, ok)
}

func (a *app) fillMsgs(w *win) {
	a.mu.Lock()
	rows, waiting := a.st.Recent(), len(a.st.Msgs)
	a.mu.Unlock()
	w.sub = "Last 10 messages"
	if len(rows) > 10 {
		w.sub = "Recent messages"
	}
	same := len(rows) == len(w.rows)
	for i := range rows {
		same = same && rows[i] == w.rows[i]
	}
	vis := func(id int, on bool) {
		call(pShowWindow, w.ctrl[id], map[bool]uintptr{true: swShow, false: swHide}[on])
	}
	vis(idList, len(rows) > 0)
	vis(idHint, len(rows) == 0)
	vis(idDismiss, waiting > 0)
	if same {
		return
	}
	w.rows = rows
	list := w.ctrl[idList]
	sendMsg(list, lbResetContent, 0, 0)
	for _, m := range rows {
		state := "dismissed"
		if m.Waiting {
			state = "waiting"
		}
		sendMsg(list, lbAddString, 0, up(m.Title+", "+shortTime(m.At)+", "+state))
	}
	call(pInvalidateRect, w.hwnd, 0, 1)
}

// pickMsg opens the message a click selected; the arrow keys only select.
func (a *app) pickMsg(w *win) {
	for k := uintptr(0x21); k <= 0x28; k++ { // Page Up to the arrow keys
		if int16(call(pGetKeyState, k)) < 0 {
			return
		}
	}
	a.openPicked(w)
}

func (a *app) openPicked(w *win) bool {
	i := int(int32(sendMsg(w.ctrl[idList], lbGetCurSel, 0, 0)))
	if i < 0 || i >= len(w.rows) {
		return false
	}
	sendMsg(w.ctrl[idList], lbSetCurSel, ^uintptr(0), 0)
	a.showMsg(w.rows[i].Seq)
	return true
}

func (a *app) dismissAll() {
	a.mu.Lock()
	a.st.DismissAll()
	a.save()
	a.mu.Unlock()
	a.stopBlink()
	a.closeKind("msg")
	a.refresh()
}

func (a *app) drawRow(w *win, d *drawItem) {
	if int(d.itemID) >= len(w.rows) {
		return
	}
	m := w.rows[d.itemID]
	back := white
	if d.state&odsSelected != 0 {
		back = hexRGB(0xeff6ff)
	}
	call(pFillRect, d.hdc, uintptr(unsafe.Pointer(&d.rc)), a.brush(back))
	line := rect{d.rc.l, d.rc.b - 1, d.rc.r, d.rc.b}
	call(pFillRect, d.hdc, uintptr(unsafe.Pointer(&line)), a.brush(hexRGB(0xf0f1f3)))
	call(pSetBkMode, d.hdc, 1)
	c, n := trayTiles[m.Level], int32(a.s(9))
	y := d.rc.t + (d.rc.b-d.rc.t-n)/2
	dot := rect{d.rc.l + int32(a.s(10)), y, d.rc.l + int32(a.s(10)) + n, y + n}
	disc(d.hdc, dot, c)
	font, tc := a.semi, ink
	if !m.Waiting {
		k := int32(a.s(2))
		disc(d.hdc, rect{dot.l + k, dot.t + k, dot.r - k, dot.b - k}, back)
		font, tc = a.font, greyInk
	}
	at := shortTime(m.At)
	tw := a.textWidth(d.hdc, at, a.font) + 2
	right := d.rc.r - int32(a.s(10))
	a.text(d.hdc, at, a.font, greyInk, rect{right - tw, d.rc.t, right, d.rc.b}, 0)
	a.text(d.hdc, m.Title, font, tc, rect{dot.r + int32(a.s(10)), d.rc.t, right - tw - int32(a.s(10)), d.rc.b}, 0)
}

func (a *app) dndUntil() string {
	if s := a.st.Settings; s.Paused(time.Now()) {
		return shortTime(s.PauseUntil)
	}
	return ""
}
