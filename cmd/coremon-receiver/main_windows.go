// Command coremon-receiver is the Coremon Receiver: a Windows tray app that
// receives the notifications a Coremon master sends to its Receiver endpoint.
// Grey: not connected; green: connected; amber or red: messages are waiting.
package main

//go:generate go run gen_rsrc.go draw.go

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"coremon/internal/receiver"
	"coremon/internal/sign"
)

var (
	version    = "0.1.0-dev"
	releaseKey = "" // the Coremon release signing key, set at build time
)

const (
	wmTray     = wmApp + 1
	wmState    = wmApp + 2
	wmUnpaired = wmApp + 3
	wmShowMe   = wmApp + 4
	wmPairDone = wmApp + 5
	wmNew      = wmApp + 6
	wmUpdate   = wmApp + 7

	hiddenClass = "CoremonReceiverHidden"
	winClass    = "CoremonReceiverWindow"
	trayRetry   = 1
	blinkTimer  = 2
	pauseTimer  = 3
	headerH     = 64
	menuMax     = 10
)

const (
	idAddr = 101 + iota
	idCode
	idHint
	idStatus
	idOpen
	idDismiss
	idUnpair
	idBody
	idTitle
	idInfo
	idUpd
	idInstall
	idPopups
	idSound
	idBlink
	idAutostart
	idPauseText
	idPauseHour
	idPauseDay
	idResume
	idTest
	idCheck
	idSettings
	idPairInfo
	idExit
	idVersion
	idShow
	idBlinkFor
)

const (
	cmdDismissAll = 900
	cmdOpen       = 901
	cmdStatus     = 902
	cmdPair       = 903
	cmdResume     = 904
	cmdDNDHour    = 905
	cmdDNDDay     = 906
	cmdExit       = 999
	cmdMsg        = 1000
)

var (
	popupModes = [][2]string{{"all", "All messages"}, {"red", "Only red (High and Urgent)"}, {"off", "Off"}}
	soundModes = [][2]string{{"red", "Only red (High and Urgent)"}, {"all", "All messages"}, {"off", "Off"}}
	blinkModes = [][2]string{{"10", "10 seconds"}, {"30", "30 seconds"}, {"120", "2 minutes"}, {"600", "10 minutes"}}
)

type win struct {
	hwnd  uintptr
	kind  string
	cw    int
	ctrl  map[int]uintptr
	sub   string
	level string
	err   bool
	seq   int64
}

type app struct {
	mu        sync.Mutex
	st        *receiver.State
	path      string
	exe       string
	connected bool
	lastErr   string
	latest    string
	pairRes   *receiver.Pairing
	pairErr   error
	fresh     []receiver.Msg
	wake      chan struct{}
	cancel    context.CancelFunc
	host      string
	user      string
	updating  bool
	updMsg    string
	updRes    func()

	inst, hwnd       uintptr
	trayOn           bool
	icons            map[string]uintptr
	bigIcon, smIcon  uintptr
	balloon          map[string]uintptr
	wins             map[uintptr]*win
	dpi              int
	font, bold, big  uintptr
	small            uintptr
	glyph, glyphBig  uintptr
	brushes          map[rgb]uintptr
	whiteBr, hdrBr   uintptr
	taskbarMsg       uint32
	logo             []byte
	logoSize         int
	menuSeq          map[int]int64
	hiddenCB, winCB  uintptr
	shownIcon, shTip string
	blinkUntil       time.Time
	blinkOff         bool
	balloonSeq       int64
}

func main() {
	runtime.LockOSThread()
	updated := len(os.Args) > 1 && os.Args[1] == "--updated"
	if !singleInstance(updated) {
		return
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	a := &app{path: filepath.Join(dir, "Coremon Receiver", "state.json"), wake: make(chan struct{}, 1),
		icons: map[string]uintptr{}, balloon: map[string]uintptr{}, wins: map[uintptr]*win{}, menuSeq: map[int]int64{}, brushes: map[rgb]uintptr{}}
	a.exe, _ = os.Executable()
	if a.exe != "" {
		os.Remove(a.exe + ".old")
	}
	a.st = receiver.Load(a.path)
	a.host, a.user = pcName(), userName()
	if a.host == "" {
		a.host, _ = os.Hostname()
	}
	if a.exe != "" {
		setAutostart(!a.st.Settings.NoAutostart, a.exe)
	}
	a.ui()
	go a.pollLoop()
	if a.st.Pairing == nil {
		a.showPair()
	}
	if updated {
		a.notice("Coremon Receiver updated", "Now running version "+version+".", "")
	}
	a.loop()
}

// singleInstance keeps one Receiver per Windows session; a second start
// shows the running one instead. After an update the new program waits for
// the old one to finish.
func singleInstance(updated bool) bool {
	for i := 0; ; i++ {
		h, _, e := pCreateMutex.Call(0, 0, up(`Local\CoremonReceiver`))
		if e != syscall.Errno(183) {
			return true
		}
		call(pCloseHandle, h)
		if !updated || i >= 40 {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if h := call(pFindWindow, up(hiddenClass), 0); h != 0 {
		postMsg(h, wmShowMe, 0, 0)
	}
	return false
}

func (a *app) s(v int) int { return v * a.dpi / 96 }

func (a *app) mkFont(pt, weight int) uintptr { return a.mkFace(pt, weight, "Segoe UI") }

func (a *app) mkFace(pt, weight int, face string) uintptr {
	return call(pCreateFont, uintptr(-int32(pt*a.dpi/72)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, up(face))
}

func dim(px []byte) []byte {
	out := append([]byte{}, px...)
	for i := 3; i < len(out); i += 4 {
		out[i] = byte(int(out[i]) * 30 / 100)
	}
	return out
}

func (a *app) ui() {
	if pSetProcessDpiAwareness.Find() == nil {
		call(pSetProcessDpiAwareness, ^uintptr(1)) // system aware
	}
	a.dpi = 96
	if pGetDpiForSystem.Find() == nil {
		if d := int(call(pGetDpiForSystem)); d > 0 {
			a.dpi = d
		}
	}
	ic := initCtrls{size: 8, icc: 0x4000}
	call(pInitCommonControlsEx, uintptr(unsafe.Pointer(&ic)))
	a.inst = call(pGetModuleHandle, 0)
	a.font, a.bold, a.big, a.small = a.mkFont(9, 400), a.mkFont(10, 600), a.mkFont(12, 600), a.mkFont(8, 400)
	a.glyph, a.glyphBig = a.mkFace(11, 400, "Segoe MDL2 Assets"), a.mkFace(15, 400, "Segoe MDL2 Assets")
	a.whiteBr = call(pGetSysColorBrush, 5)
	a.hdrBr = call(pCreateSolidBrush, colorRef(headerBG))
	sm := int(call(pGetSystemMetrics, smCxSmIcon))
	bg := int(call(pGetSystemMetrics, smCxIcon))
	for k, c := range trayTiles {
		px := drawLogo(sm, &c)
		a.icons[k] = makeIcon(px, sm)
		a.icons[k+"-dim"] = makeIcon(dim(px), sm)
		a.balloon[k] = makeIcon(drawLogo(bg, &c), bg)
	}
	a.bigIcon, a.smIcon = makeIcon(drawLogo(bg, nil), bg), makeIcon(drawLogo(sm, nil), sm)
	a.logoSize = a.s(40)
	a.logo = onto(drawLogo(a.logoSize, nil), headerBG)

	a.hiddenCB = syscall.NewCallback(a.hiddenProc)
	a.winCB = syscall.NewCallback(a.winProc)
	cursor := call(pLoadCursor, 0, 32512)
	for _, c := range []struct {
		name string
		cb   uintptr
	}{{hiddenClass, a.hiddenCB}, {winClass, a.winCB}} {
		wc := wndClassEx{wndProc: c.cb, instance: a.inst, icon: a.bigIcon, iconSm: a.smIcon, cursor: cursor, background: 6, className: u16(c.name)}
		wc.size = uint32(unsafe.Sizeof(wc))
		call(pRegisterClassEx, uintptr(unsafe.Pointer(&wc)))
	}
	a.hwnd = call(pCreateWindowEx, 0, up(hiddenClass), up("Coremon Receiver"), wsOverlapped, 0, 0, 0, 0, 0, 0, a.inst, 0)
	a.taskbarMsg = uint32(call(pRegisterWindowMessage, up("TaskbarCreated")))
	call(pSetTimer, a.hwnd, pauseTimer, 30000, 0)
	a.tray()
}

func (a *app) loop() {
	var m msg
	for {
		if r := call(pGetMessage, uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			break
		}
		root := call(pGetAncestor, m.hwnd, gaRoot)
		if _, ok := a.wins[root]; ok && call(pIsDialogMessage, root, uintptr(unsafe.Pointer(&m))) != 0 {
			continue
		}
		call(pTranslateMessage, uintptr(unsafe.Pointer(&m)))
		call(pDispatchMessage, uintptr(unsafe.Pointer(&m)))
	}
	if a.trayOn {
		nid := a.nid()
		call(pShellNotifyIcon, nimDelete, uintptr(unsafe.Pointer(&nid)))
	}
	if a.updRes != nil {
		a.updRes()
	}
}

// ---- tray ----

func (a *app) nid() notifyIconData {
	n := notifyIconData{wnd: a.hwnd, id: 1}
	n.size = uint32(unsafe.Sizeof(n))
	return n
}

func putStr(dst []uint16, s string) {
	t := utf16.Encode([]rune(s))
	if len(t) > len(dst)-1 {
		t = t[:len(dst)-1]
	}
	copy(dst, t)
}

func (a *app) iconState() (string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	lv, n := a.st.Level(), len(a.st.Msgs)
	var line string
	key := "grey"
	switch {
	case a.st.Pairing == nil:
		line = "Not paired"
	case a.connected:
		key, line = "green", "Connected"
	default:
		line = "Not connected"
	}
	if lv != "" {
		key = lv
	}
	if n > 0 {
		line += fmt.Sprintf(" · %d message%s", n, map[bool]string{true: "", false: "s"}[n == 1])
	}
	if s := a.st.Settings; s.Paused(time.Now()) {
		line += "\nDo Not Disturb until " + shortTime(s.PauseUntil)
	}
	return key, "Coremon Receiver\n" + line
}

func (a *app) tray() {
	key, tip := a.iconState()
	if a.blinkOff && key != "grey" && key != "green" {
		key += "-dim"
	}
	nid := a.nid()
	nid.flags, nid.callbackMsg, nid.icon = nifMsg|nifIcon|nifTip|nifShowTip, wmTray, a.icons[key]
	putStr(nid.tip[:], tip)
	op := uintptr(nimModify)
	if !a.trayOn {
		op = nimAdd
	}
	if call(pShellNotifyIcon, op, uintptr(unsafe.Pointer(&nid))) != 0 {
		if !a.trayOn {
			v := a.nid()
			v.version = 4
			call(pShellNotifyIcon, nimSetVersion, uintptr(unsafe.Pointer(&v)))
		}
		a.trayOn = true
		a.shownIcon, a.shTip = key, tip
		return
	}
	if !a.trayOn {
		call(pSetTimer, a.hwnd, trayRetry, 3000, 0)
	}
}

// notice shows a Windows notification from the tray icon; level picks its icon.
func (a *app) notice(title, body, level string) {
	if !a.trayOn {
		return
	}
	nid := a.nid()
	nid.flags = nifInfo
	putStr(nid.infoTitle[:], clip(title, 63))
	putStr(nid.info[:], body)
	nid.infoFlags = niifNoSound
	if ic := a.balloon[level]; ic != 0 {
		nid.infoFlags |= niifUser | niifLargeIcon
		nid.balloonIcon = ic
	}
	call(pShellNotifyIcon, nimModify, uintptr(unsafe.Pointer(&nid)))
}

// arrived handles new messages: pop-up, sound and blinking, as set.
func (a *app) arrived(fresh []receiver.Msg) {
	a.mu.Lock()
	set := a.st.Settings
	a.mu.Unlock()
	if len(fresh) == 0 || set.Paused(time.Now()) {
		return
	}
	if pop := receiver.Wanted(set.PopupMode(), fresh); len(pop) > 0 {
		last := pop[len(pop)-1]
		level := "amber"
		var lines []string
		for i := len(pop) - 1; i >= 0; i-- {
			if pop[i].Level == "red" {
				level = "red"
			}
			lines = append(lines, "• "+clip(pop[i].Title, 80))
		}
		title, body := last.Title, clip(strings.Join(strings.Fields(last.Body), " "), 250)
		if len(pop) > 1 {
			title, body = fmt.Sprintf("%d new messages from Coremon", len(pop)), clip(strings.Join(lines, "\n"), 250)
		}
		a.balloonSeq = last.Seq
		a.notice(title, body, level)
	}
	if snd := receiver.Wanted(set.SoundMode(), fresh); len(snd) > 0 {
		alias := "Notification.Default"
		for _, m := range snd {
			if m.Level == "red" {
				alias = "SystemHand"
			}
		}
		playSound(alias)
	}
	if !set.NoBlink {
		a.blinkUntil = time.Now().Add(time.Duration(set.BlinkTime()) * time.Second)
		call(pSetTimer, a.hwnd, blinkTimer, 500, 0)
	}
}

func (a *app) blink() {
	key, _ := a.iconState()
	if time.Now().After(a.blinkUntil) || key == "grey" || key == "green" {
		call(pKillTimer, a.hwnd, blinkTimer)
		a.blinkOff = false
	} else {
		a.blinkOff = !a.blinkOff
	}
	a.tray()
}

func (a *app) stopBlink() {
	a.blinkUntil = time.Time{}
	call(pKillTimer, a.hwnd, blinkTimer)
	if a.blinkOff {
		a.blinkOff = false
		a.tray()
	}
}

func (a *app) menu() {
	m := call(pCreatePopupMenu)
	defer call(pDestroyMenu, m)
	add := func(id int, text string, flags uintptr) {
		call(pAppendMenu, m, flags, uintptr(id), up(strings.ReplaceAll(text, "&", "&&")))
	}
	sep := func() { call(pAppendMenu, m, mfSeparator, 0, 0) }
	_, tip := a.iconState()
	a.mu.Lock()
	paired := a.st.Pairing != nil
	msgs := append([]receiver.Msg{}, a.st.Msgs...)
	paused := a.st.Settings.Paused(time.Now())
	a.mu.Unlock()
	clear(a.menuSeq)
	for _, l := range strings.Split(tip, "\n")[1:] {
		add(0, l, mfGrayed)
	}
	sep()
	if paired {
		if len(msgs) == 0 {
			add(0, "No messages waiting", mfGrayed)
		}
		for i := 0; i < len(msgs) && i < menuMax; i++ {
			mm := msgs[len(msgs)-1-i]
			mark := "○"
			if mm.Level == "red" {
				mark = "●"
			}
			add(cmdMsg+i, fmt.Sprintf("%s  %s\t%s", mark, clip(mm.Title, 60), shortTime(mm.At)), mfString)
			a.menuSeq[cmdMsg+i] = mm.Seq
		}
		if len(msgs) > menuMax {
			add(0, fmt.Sprintf("…and %d older", len(msgs)-menuMax), mfGrayed)
		}
		if len(msgs) > 0 {
			add(cmdDismissAll, "Dismiss all", mfString)
		}
		sep()
		add(cmdOpen, "Open Coremon", mfString)
	} else {
		add(cmdPair, "Pair with Coremon…", mfString)
	}
	if paused {
		add(cmdResume, "Turn off Do Not Disturb", mfString)
	} else {
		add(cmdDNDHour, "Do Not Disturb for 1 hour", mfString)
		add(cmdDNDDay, "Do Not Disturb until tomorrow", mfString)
	}
	add(cmdStatus, "Settings…", mfString)
	sep()
	add(cmdExit, "Exit", mfString)
	var pt point
	call(pGetCursorPos, uintptr(unsafe.Pointer(&pt)))
	call(pSetForegroundWindow, a.hwnd)
	cmd := int(call(pTrackPopupMenu, m, tpmReturn|tpmNoNotify|tpmRightBtn|tpmBottom, uintptr(pt.x), uintptr(pt.y), 0, a.hwnd, 0))
	postMsg(a.hwnd, wmNull, 0, 0)
	switch {
	case cmd == cmdExit:
		call(pPostQuitMessage, 0)
	case cmd == cmdPair:
		a.showPair()
	case cmd == cmdStatus:
		a.showSettings()
	case cmd == cmdOpen:
		a.openCoremon("")
	case cmd == cmdResume:
		a.setPause(0)
	case cmd == cmdDNDHour:
		a.setPause(time.Now().Add(time.Hour).Unix())
	case cmd == cmdDNDDay:
		a.setPause(receiver.PauseTomorrow(time.Now()).Unix())
	case cmd == cmdDismissAll:
		a.mu.Lock()
		a.st.Msgs = nil
		a.save()
		a.mu.Unlock()
		a.stopBlink()
		a.closeKind("msg")
		a.refresh()
	case cmd >= cmdMsg:
		if seq, ok := a.menuSeq[cmd]; ok {
			a.showMsg(seq)
		}
	}
}

func clip(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}

func shortTime(at int64) string {
	t := time.Unix(at, 0)
	if y, m, d := t.Date(); y == time.Now().Year() && m == time.Now().Month() && d == time.Now().Day() {
		return t.Format("15:04")
	}
	return t.Format("2 Jan 15:04")
}

func (a *app) onClick() {
	a.mu.Lock()
	paired := a.st.Pairing != nil
	var seq int64
	if n := len(a.st.Msgs); n > 0 {
		seq = a.st.Msgs[n-1].Seq
	}
	a.mu.Unlock()
	a.stopBlink()
	switch {
	case !paired:
		a.showPair()
	case seq != 0:
		a.showMsg(seq)
	default:
		a.showStatus()
	}
}

func (a *app) refresh() {
	if key, tip := a.iconState(); key != strings.TrimSuffix(a.shownIcon, "-dim") || tip != a.shTip || !a.trayOn {
		a.tray()
	}
	for _, k := range []string{"status", "settings"} {
		if w := a.find(k); w != nil {
			a.fillStatus(w)
		}
	}
}

func (a *app) hiddenProc(h, m, wp, lp uintptr) uintptr {
	switch uint32(m) {
	case wmTray:
		switch uint32(lp & 0xffff) {
		case ninSelect, ninKeySelect:
			a.onClick()
		case wmContextMenu:
			a.menu()
		case ninBalloonClk:
			a.stopBlink()
			if a.balloonSeq != 0 {
				a.showMsg(a.balloonSeq)
			}
		}
		return 0
	case wmState:
		a.refresh()
		return 0
	case wmNew:
		a.mu.Lock()
		fresh := a.fresh
		a.fresh = nil
		a.mu.Unlock()
		a.refresh()
		a.arrived(fresh)
		return 0
	case wmUnpaired:
		a.refresh()
		a.closeKind("msg")
		a.showPair()
		return 0
	case wmShowMe:
		a.onClick()
		return 0
	case wmPairDone:
		a.pairDone()
		return 0
	case wmUpdate:
		a.updateStep()
		return 0
	case wmTimer:
		switch wp {
		case trayRetry:
			a.tray()
			if a.trayOn {
				call(pKillTimer, h, trayRetry)
			}
		case blinkTimer:
			a.blink()
		case pauseTimer:
			a.refresh()
		}
		return 0
	}
	if a.taskbarMsg != 0 && uint32(m) == a.taskbarMsg {
		a.trayOn = false
		a.tray()
		return 0
	}
	return call(pDefWindowProc, h, m, wp, lp)
}

// ---- windows ----

func (a *app) find(kind string) *win {
	for _, w := range a.wins {
		if w.kind == kind {
			return w
		}
	}
	return nil
}

func (a *app) closeKind(kind string) {
	if w := a.find(kind); w != nil {
		call(pDestroyWindow, w.hwnd)
	}
}

func (a *app) newWin(kind, title string, cw, ch int, corner bool) *win {
	a.closeKind(kind)
	style := uintptr(wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox)
	r := rect{0, 0, int32(a.s(cw)), int32(a.s(ch))}
	call(pAdjustWindowRectEx, uintptr(unsafe.Pointer(&r)), style, 0, wsExControlParnt)
	w, h := r.r-r.l, r.b-r.t
	var wa rect
	call(pSystemParametersInfo, 0x30, 0, uintptr(unsafe.Pointer(&wa)), 0)
	x, y := wa.l+(wa.r-wa.l-w)/2, wa.t+(wa.b-wa.t-h)/2
	if corner {
		x, y = wa.r-w-int32(a.s(16)), wa.b-h-int32(a.s(16))
	}
	hwnd := call(pCreateWindowEx, wsExControlParnt, up(winClass), up(title), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, a.inst, 0)
	sendMsg(hwnd, wmSetIcon, 0, a.smIcon)
	sendMsg(hwnd, wmSetIcon, 1, a.bigIcon)
	wn := &win{hwnd: hwnd, kind: kind, cw: a.s(cw), ctrl: map[int]uintptr{}}
	a.wins[hwnd] = wn
	return wn
}

func (a *app) ctl(w *win, id int, class, text string, style, ex uintptr, x, y, cw, ch int, font uintptr) uintptr {
	h := call(pCreateWindowEx, ex, up(class), up(text), wsChild|wsVisible|style, uintptr(a.s(x)), uintptr(a.s(y)), uintptr(a.s(cw)), uintptr(a.s(ch)), w.hwnd, uintptr(id), a.inst, 0)
	sendMsg(h, wmSetFont, font, 1)
	if id != 0 {
		w.ctrl[id] = h
	}
	return h
}

func (a *app) show(w *win, focus uintptr) {
	call(pShowWindow, w.hwnd, swShow)
	call(pSetForegroundWindow, w.hwnd)
	if focus != 0 {
		call(pSetFocus, focus)
	}
}

func (a *app) winProc(h, m, wp, lp uintptr) uintptr {
	w := a.wins[h]
	if w == nil {
		return call(pDefWindowProc, h, m, wp, lp)
	}
	switch uint32(m) {
	case wmCommand:
		id, code := loword(wp), hiword(wp)
		if code == 0 || (code == cbnSelChange && (id == idPopups || id == idSound || id == idBlinkFor)) {
			a.command(w, id)
		}
		return 0
	case wmCtlColorStat, wmCtlColorEdit:
		call(pSetBkColor, wp, colorRef(white))
		switch {
		case (lp == w.ctrl[idStatus] || lp == w.ctrl[idUpd]) && w.err:
			call(pSetTextColor, wp, colorRef(hexRGB(0xb91c1c)))
		case lp == w.ctrl[idHint] || lp == w.ctrl[idPauseText] || lp == w.ctrl[idVersion]:
			call(pSetTextColor, wp, colorRef(hexRGB(0x6b7280)))
		}
		return a.whiteBr
	case wmCtlColorBtn:
		if w.kind == "status" {
			return a.brush(a.btnBack(w, lp))
		}
	case wmDrawItem:
		a.drawButton(*(**drawItem)(unsafe.Pointer(&lp)))
		return 1
	case wmPrintClient:
		a.draw(w, wp)
		return 0
	case wmPaint:
		var ps paintStruct
		hdc := call(pBeginPaint, w.hwnd, uintptr(unsafe.Pointer(&ps)))
		a.draw(w, hdc)
		call(pEndPaint, w.hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmClose:
		call(pDestroyWindow, h)
		return 0
	case wmDestroy:
		delete(a.wins, h)
		return 0
	}
	return call(pDefWindowProc, h, m, wp, lp)
}

func (a *app) r(l, t, r, b int) rect {
	return rect{int32(a.s(l)), int32(a.s(t)), int32(a.s(r)), int32(a.s(b))}
}

func (a *app) text(hdc uintptr, s string, font uintptr, c rgb, r rect, flags uintptr) {
	call(pSelectObject, hdc, font)
	call(pSetTextColor, hdc, colorRef(c))
	call(pDrawText, hdc, up(s), ^uintptr(0), uintptr(unsafe.Pointer(&r)), dtSingle|dtVCenter|dtNoPrefix|dtEndEllips|flags)
}

func (a *app) textWidth(hdc uintptr, s string, font uintptr) int32 {
	call(pSelectObject, hdc, font)
	r := rect{}
	call(pDrawText, hdc, up(s), ^uintptr(0), uintptr(unsafe.Pointer(&r)), dtSingle|dtNoPrefix|dtCalcRect)
	return r.r - r.l
}

func (a *app) brush(c rgb) uintptr {
	if b, ok := a.brushes[c]; ok {
		return b
	}
	b := call(pCreateSolidBrush, colorRef(c))
	a.brushes[c] = b
	return b
}

func (a *app) draw(w *win, hdc uintptr) {
	hdr := rect{0, 0, int32(w.cw), int32(a.s(headerH))}
	call(pFillRect, hdc, uintptr(unsafe.Pointer(&hdr)), a.hdrBr)
	blit(hdc, a.logo, a.logoSize, a.s(14), a.s(12))
	call(pSetBkMode, hdc, 1)
	right := w.cw*96/a.dpi - 12
	if w.sub == "" {
		a.text(hdc, "Coremon Receiver", a.big, white, a.r(66, 10, right, 54), 0)
	} else {
		a.text(hdc, "Coremon Receiver", a.big, white, a.r(66, 10, right, 36), 0)
		a.text(hdc, w.sub, a.font, hexRGB(0x9ca3af), a.r(66, 34, right, 54), 0)
	}
	if c, ok := trayTiles[w.level]; ok {
		st := rect{0, int32(a.s(headerH)), int32(w.cw), int32(a.s(headerH + 4))}
		call(pFillRect, hdc, uintptr(unsafe.Pointer(&st)), a.brush(c))
	}
	if w.kind == "status" {
		a.drawMain(hdc)
	}
}

func (a *app) command(w *win, id int) {
	switch {
	case id == idCancel:
		call(pDestroyWindow, w.hwnd)
	case w.kind == "pair" && id == idOK:
		a.pair(w)
	case id == idOpen:
		click := ""
		if w.kind == "msg" {
			a.mu.Lock()
			if m := a.st.Find(w.seq); m != nil {
				click = m.Click
			}
			a.mu.Unlock()
		}
		a.openCoremon(click)
	case w.kind == "msg" && (id == idDismiss || id == idOK):
		a.mu.Lock()
		a.st.Dismiss(w.seq)
		a.save()
		a.mu.Unlock()
		call(pDestroyWindow, w.hwnd)
		a.refresh()
	case w.kind == "status" || w.kind == "settings":
		a.statusCommand(w, id)
	}
}

func (a *app) openCoremon(click string) {
	if click != "" {
		openURL(click)
		return
	}
	a.mu.Lock()
	u := ""
	if p := a.st.Pairing; p != nil {
		u = p.OpenURL
	}
	a.mu.Unlock()
	openURL(u)
}

func (a *app) showPair() {
	if w := a.find("pair"); w != nil {
		a.show(w, w.ctrl[idAddr])
		return
	}
	w := a.newWin("pair", "Coremon Receiver", 420, 318, false)
	w.sub = "Pair this PC with your Coremon master"
	a.mu.Lock()
	last := a.st.LastAddr
	a.mu.Unlock()
	a.ctl(w, 0, "STATIC", "Master address", ssNoPrefix, 0, 20, 80, 380, 18, a.font)
	addr := a.ctl(w, idAddr, "EDIT", receiver.ShowAddress(last), wsTabStop|esAutoHScroll, wsExClientEdge, 20, 100, 380, 26, a.font)
	sendMsg(addr, emSetCueBnr, 1, up("for example 192.168.1.10 or coremon.home"))
	a.ctl(w, 0, "STATIC", "Pairing code", ssNoPrefix, 0, 20, 136, 380, 18, a.font)
	code := a.ctl(w, idCode, "EDIT", "", wsTabStop|esAutoHScroll|esUppercase, wsExClientEdge, 20, 156, 200, 26, a.font)
	sendMsg(code, emSetCueBnr, 1, up("XXXX-XXXX-XXXX"))
	a.ctl(w, idHint, "STATIC", "In Coremon, open Settings → Notifications → Endpoints → Receiver and click Pair app.", ssNoPrefix, 0, 20, 192, 380, 36, a.font)
	a.ctl(w, idStatus, "STATIC", "", ssNoPrefix, 0, 20, 234, 380, 36, a.font)
	a.ctl(w, idOK, "BUTTON", "Pair", wsTabStop|bsDefPush, 0, 214, 276, 90, 30, a.font)
	a.ctl(w, idCancel, "BUTTON", "Cancel", wsTabStop, 0, 310, 276, 90, 30, a.font)
	focus := addr
	if last != "" {
		focus = code
	}
	a.show(w, focus)
}

func (a *app) pair(w *win) {
	addr, code := windowText(w.ctrl[idAddr]), windowText(w.ctrl[idCode])
	call(pEnableWindow, w.ctrl[idOK], 0)
	w.err = false
	setText(w.ctrl[idStatus], "Connecting…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		p, err := receiver.Pair(ctx, addr, code, a.host, a.user, version)
		a.mu.Lock()
		a.pairRes, a.pairErr = p, err
		a.mu.Unlock()
		postMsg(a.hwnd, wmPairDone, 0, 0)
	}()
}

func (a *app) pairDone() {
	a.mu.Lock()
	p, err := a.pairRes, a.pairErr
	if err == nil && p != nil {
		a.st.Unpaired()
		a.st.Pairing, a.st.LastAddr = p, p.Address
		a.save()
	}
	a.mu.Unlock()
	w := a.find("pair")
	if err != nil {
		if w != nil {
			w.err = true
			setText(w.ctrl[idStatus], err.Error())
			call(pEnableWindow, w.ctrl[idOK], 1)
		}
		return
	}
	a.kick()
	a.closeKind("pair")
	a.refresh()
	a.showStatus()
}

// ---- main window and settings window ----

func (a *app) combo(w *win, id int, modes [][2]string, cur string, x, y, cw int) {
	h := a.ctl(w, id, "COMBOBOX", "", cbsDropList|wsVScroll|wsTabStop, 0, x, y, cw, 160, a.font)
	for i, m := range modes {
		sendMsg(h, cbAddString, 0, up(m[1]))
		if m[0] == cur {
			sendMsg(h, cbSetCurSel, uintptr(i), 0)
		}
	}
}

func (a *app) check(w *win, id int, text string, on bool, y, cw int) {
	h := a.ctl(w, id, "BUTTON", text, bsAutoCheck|wsTabStop, 0, 20, y, cw, 22, a.font)
	if on {
		sendMsg(h, bmSetCheck, 1, 0)
	}
}

// showStatus is the main window: status, updates and Do Not Disturb.
func (a *app) showStatus() {
	if w := a.find("status"); w != nil {
		a.fillStatus(w)
		a.show(w, 0)
		return
	}
	w := a.newWin("status", "Coremon Receiver", 460, 380, true)
	a.ctl(w, idShow, "BUTTON", "Show", wsTabStop, 0, 356, 102, 72, 28, a.font)
	a.ctl(w, idUpd, "STATIC", "", ssNoPrefix, 0, 22, 214, 290, 22, a.font)
	a.ctl(w, idInstall, "BUTTON", "Install update", wsTabStop, 0, 320, 210, 120, 28, a.font)
	a.ctl(w, idPauseHour, "BUTTON", "1 hour", wsTabStop, 0, 52, 280, 96, 26, a.font)
	a.ctl(w, idPauseDay, "BUTTON", "Until tomorrow", wsTabStop, 0, 154, 280, 120, 26, a.font)
	a.ctl(w, idResume, "BUTTON", "Turn off", wsTabStop, 0, 280, 280, 90, 26, a.font)
	a.ctl(w, idOpen, "BUTTON", "Open Coremon", wsTabStop|bsOwnerDraw, 0, 20, 334, 124, 30, a.font)
	a.ctl(w, idSettings, "BUTTON", "Settings…", wsTabStop, 0, 152, 334, 100, 30, a.font)
	ok := a.ctl(w, idOK, "BUTTON", "Close", wsTabStop|bsDefPush, 0, 340, 334, 100, 30, a.font)
	a.fillStatus(w)
	a.show(w, ok)
}

// showSettings holds what is set once: pop-ups, sound, start-up, updates and the pairing.
func (a *app) showSettings() {
	if w := a.find("settings"); w != nil {
		a.fillStatus(w)
		a.show(w, 0)
		return
	}
	a.mu.Lock()
	set := a.st.Settings
	a.mu.Unlock()
	w := a.newWin("settings", "Coremon Receiver settings", 480, 420, true)
	w.sub = "Settings for this PC"
	a.ctl(w, 0, "STATIC", "Pop-ups", ssNoPrefix, 0, 20, 84, 180, 20, a.font)
	a.combo(w, idPopups, popupModes, set.PopupMode(), 210, 80, 250)
	a.ctl(w, 0, "STATIC", "Sound", ssNoPrefix, 0, 20, 118, 180, 20, a.font)
	a.combo(w, idSound, soundModes, set.SoundMode(), 210, 114, 250)
	a.check(w, idBlink, "Blink the tray icon for", !set.NoBlink, 150, 160)
	a.combo(w, idBlinkFor, blinkModes, strconv.Itoa(set.BlinkTime()), 184, 148, 110)
	call(pEnableWindow, w.ctrl[idBlinkFor], onOff(!set.NoBlink))
	a.ctl(w, 0, "STATIC", "on a new message", ssNoPrefix, 0, 302, 153, 158, 20, a.font)
	a.check(w, idAutostart, "Start with Windows", !set.NoAutostart, 176, 440)
	a.ctl(w, idTest, "BUTTON", "Test pop-up", wsTabStop, 0, 20, 210, 110, 30, a.font)
	a.ctl(w, idCheck, "BUTTON", "Check for updates", wsTabStop, 0, 138, 210, 130, 30, a.font)
	a.ctl(w, idUpd, "STATIC", "", ssNoPrefix, 0, 278, 216, 182, 22, a.font)
	a.ctl(w, 0, "STATIC", "", ssEtchedHorz, 0, 20, 256, 440, 2, a.font)
	a.ctl(w, idPairInfo, "STATIC", "", ssNoPrefix, 0, 20, 270, 440, 40, a.font)
	a.ctl(w, idUnpair, "BUTTON", "Unpair…", wsTabStop, 0, 20, 314, 100, 30, a.font)
	a.ctl(w, 0, "STATIC", "", ssEtchedHorz, 0, 20, 360, 440, 2, a.font)
	a.ctl(w, idExit, "BUTTON", "Exit", wsTabStop, 0, 20, 376, 100, 30, a.font)
	a.ctl(w, idVersion, "STATIC", "Version "+version, ssNoPrefix|ssCenter, 0, 130, 383, 220, 20, a.font)
	ok := a.ctl(w, idOK, "BUTTON", "Close", wsTabStop|bsDefPush, 0, 360, 376, 100, 30, a.font)
	a.fillStatus(w)
	a.show(w, ok)
}

func onOff(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// fillStatus updates the main window or the settings window.
func (a *app) fillStatus(w *win) {
	a.mu.Lock()
	set, latest := a.st.Settings, a.latest
	paired := a.st.Pairing != nil
	addr := ""
	if paired {
		addr = receiver.ShowAddress(a.st.Pairing.Address)
	}
	upd, busy := a.updMsg, a.updating
	a.mu.Unlock()
	newer := receiver.Newer(latest, version)
	if upd == "" && newer {
		upd = "Version " + latest + " is available."
	}
	setText(w.ctrl[idUpd], upd)
	if w.kind == "settings" {
		call(pEnableWindow, w.ctrl[idCheck], onOff(!busy && paired))
		info := "Not paired with a Coremon master."
		if paired {
			info = fmt.Sprintf("Paired with %s as %s (%s).", addr, a.host, a.user)
		}
		setText(w.ctrl[idPairInfo], info)
		setText(w.ctrl[idUnpair], map[bool]string{true: "Unpair…", false: "Pair…"}[paired])
		return
	}
	v := a.mainView()
	w.level = v.key
	vis := func(id int, on bool) {
		call(pShowWindow, w.ctrl[id], map[bool]uintptr{true: swShow, false: swHide}[on])
	}
	vis(idInstall, !busy && paired && newer && releaseKey != "")
	vis(idShow, v.msgs > 0)
	call(pEnableWindow, w.ctrl[idOpen], onOff(paired))
	call(pEnableWindow, w.ctrl[idResume], onOff(set.Paused(time.Now())))
	call(pInvalidateRect, w.hwnd, 0, 1)
}

type mainView struct {
	key, head, reason, glyph string
	addr, pc                 string
	msgs                     int
	dnd                      string
	dndOn                    bool
}

func (a *app) mainView() mainView {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := mainView{key: "grey", glyph: "\uE711", pc: a.host, msgs: len(a.st.Msgs)}
	reason := "Connecting…"
	if a.lastErr != "" {
		reason = a.lastErr
	}
	switch p := a.st.Pairing; {
	case p == nil:
		v.head, v.addr = "Not paired", "No Coremon master"
	default:
		v.addr = receiver.ShowAddress(p.Address)
		switch {
		case v.msgs > 0:
			v.key, v.glyph = a.st.Level(), "\uE715"
			v.head = fmt.Sprintf("%d message%s waiting", v.msgs, map[bool]string{true: "", false: "s"}[v.msgs == 1])
			if !a.connected {
				v.reason = "Not connected: " + reason
			}
		case a.connected:
			v.key, v.glyph, v.head = "green", "\uE73E", "Nothing to report"
		default:
			v.head, v.reason = "Not connected", reason
		}
	}
	if s := a.st.Settings; s.Paused(time.Now()) {
		v.dndOn, v.dnd = true, " · until "+shortTime(s.PauseUntil)+": no pop-ups, sound or blinking"
	} else {
		v.dnd = " · off"
	}
	return v
}

// card colours per state: fill, border, text.
var cardColors = map[string][3]rgb{
	"green": {hexRGB(0xf0fdf4), hexRGB(0xbbf7d0), hexRGB(0x14532d)},
	"amber": {hexRGB(0xfffbeb), hexRGB(0xfde68a), hexRGB(0x78350f)},
	"red":   {hexRGB(0xfef2f2), hexRGB(0xfecaca), hexRGB(0x7f1d1d)},
	"grey":  {hexRGB(0xf3f4f6), hexRGB(0xe5e7eb), hexRGB(0x374151)},
}

var (
	dndOff = [2]rgb{hexRGB(0xf5f3ff), hexRGB(0xddd6fe)}
	dndOn  = [2]rgb{hexRGB(0xede9fe), hexRGB(0xa78bfa)}
)

func (a *app) drawMain(hdc uintptr) {
	v := a.mainView()
	cc := cardColors[v.key]
	roundBox(hdc, a.r(20, 84, 440, 148), cc[0], cc[1], a.s(12))
	disc(hdc, a.r(34, 96, 74, 136), trayTiles[v.key])
	a.text(hdc, v.glyph, a.glyphBig, white, a.r(34, 96, 74, 136), dtCenter)
	textR := 440 - 14
	if v.msgs > 0 {
		textR = 348
	}
	if v.reason == "" {
		a.text(hdc, v.head, a.big, cc[2], a.r(88, 84, textR, 148), 0)
	} else {
		a.text(hdc, v.head, a.big, cc[2], a.r(88, 92, textR, 116), 0)
		a.text(hdc, v.reason, a.font, hexRGB(0x4b5563), a.r(88, 116, textR, 136), 0)
	}
	grey, ink := hexRGB(0x6b7280), hexRGB(0x1f2937)
	a.text(hdc, "\uE774", a.glyph, grey, a.r(22, 160, 42, 182), dtCenter)
	a.text(hdc, v.addr, a.font, ink, a.r(50, 160, 440, 182), 0)
	a.text(hdc, "\uE7F4", a.glyph, grey, a.r(22, 184, 42, 206), dtCenter)
	a.text(hdc, v.pc, a.font, ink, a.r(50, 184, 440, 206), 0)
	dc := dndOff
	if v.dndOn {
		dc = dndOn
	}
	roundBox(hdc, a.r(20, 246, 440, 314), dc[0], dc[1], a.s(12))
	violet := hexRGB(0x4c1d95)
	a.text(hdc, "\uE708", a.glyph, violet, a.r(30, 252, 48, 276), dtCenter)
	tw := a.textWidth(hdc, "Do Not Disturb", a.bold)
	a.text(hdc, "Do Not Disturb", a.bold, violet, a.r(52, 252, 430, 276), 0)
	r := a.r(0, 252, 430, 276)
	r.l = int32(a.s(52)) + tw
	a.text(hdc, v.dnd, a.font, hexRGB(0x6d28d9), r, 0)
}

// btnBack is the colour behind a button of the main window.
func (a *app) btnBack(w *win, h uintptr) rgb {
	switch h {
	case w.ctrl[idShow]:
		return cardColors[a.mainView().key][0]
	case w.ctrl[idPauseHour], w.ctrl[idPauseDay], w.ctrl[idResume]:
		if a.mainView().dndOn {
			return dndOn[0]
		}
		return dndOff[0]
	}
	return white
}

// drawButton paints the blue Open Coremon button.
func (a *app) drawButton(d *drawItem) {
	fill, ink := hexRGB(0x2563eb), white
	switch {
	case d.state&odsDisabled != 0:
		fill, ink = hexRGB(0xe5e7eb), hexRGB(0x9ca3af)
	case d.state&odsSelected != 0:
		fill = hexRGB(0x1d4ed8)
	}
	call(pFillRect, d.hdc, uintptr(unsafe.Pointer(&d.rc)), a.whiteBr)
	roundBox(d.hdc, d.rc, fill, fill, a.s(8))
	call(pSetBkMode, d.hdc, 1)
	a.text(d.hdc, windowText(d.item), a.font, ink, d.rc, dtCenter)
	if d.state&odsFocus != 0 {
		f := rect{d.rc.l + 3, d.rc.t + 3, d.rc.r - 3, d.rc.b - 3}
		call(pDrawFocusRect, d.hdc, uintptr(unsafe.Pointer(&f)))
	}
}

func (a *app) setPause(until int64) {
	a.mu.Lock()
	a.st.Settings.PauseUntil = until
	a.save()
	a.mu.Unlock()
	if until != 0 {
		a.stopBlink()
	}
	a.refresh()
}

func (a *app) statusCommand(w *win, id int) {
	sel := func(id int, modes [][2]string) string {
		if i := int(sendMsg(w.ctrl[id], cbGetCurSel, 0, 0)); i >= 0 && i < len(modes) {
			return modes[i][0]
		}
		return ""
	}
	checked := func(id int) bool { return sendMsg(w.ctrl[id], bmGetCheck, 0, 0) == 1 }
	switch id {
	case idOK:
		call(pDestroyWindow, w.hwnd)
	case idSettings:
		a.showSettings()
	case idPopups, idSound, idBlink, idBlinkFor, idAutostart:
		a.mu.Lock()
		s := &a.st.Settings
		s.Popups, s.Sound = sel(idPopups, popupModes), sel(idSound, soundModes)
		s.NoBlink, s.NoAutostart = !checked(idBlink), !checked(idAutostart)
		s.BlinkSecs, _ = strconv.Atoi(sel(idBlinkFor, blinkModes))
		noAuto := s.NoAutostart
		a.save()
		a.mu.Unlock()
		if id == idAutostart && a.exe != "" {
			setAutostart(!noAuto, a.exe)
		}
		if id == idBlink {
			call(pEnableWindow, w.ctrl[idBlinkFor], onOff(checked(idBlink)))
			a.stopBlink()
		}
	case idPauseHour:
		a.setPause(time.Now().Add(time.Hour).Unix())
	case idPauseDay:
		a.setPause(receiver.PauseTomorrow(time.Now()).Unix())
	case idResume:
		a.setPause(0)
	case idTest:
		a.notice("Coremon Receiver test", "Pop-ups work on this PC. Messages from Coremon look like this.", "amber")
		a.mu.Lock()
		snd := a.st.Settings.SoundMode()
		a.mu.Unlock()
		if snd == "all" {
			playSound("Notification.Default")
		}
	case idCheck, idInstall:
		a.checkUpdate()
	case idUnpair:
		a.mu.Lock()
		paired := a.st.Pairing != nil
		a.mu.Unlock()
		if paired {
			a.unpair(w)
		} else {
			call(pDestroyWindow, w.hwnd)
			a.showPair()
		}
	case idShow:
		a.mu.Lock()
		var seq int64
		if n := len(a.st.Msgs); n > 0 {
			seq = a.st.Msgs[n-1].Seq
		}
		a.mu.Unlock()
		if seq != 0 {
			a.showMsg(seq)
		}
	case idExit:
		if messageBox(w.hwnd, "Exit Coremon Receiver? You won't get notifications until it is started again.", "Coremon Receiver", mbYesNo|mbIconQ) == idYes {
			call(pPostQuitMessage, 0)
		}
	}
}
func (a *app) unpair(w *win) {
	if messageBox(w.hwnd, "Unpair this PC from Coremon? It stops receiving messages until it is paired again.", "Coremon Receiver", mbYesNo|mbIconQ) != idYes {
		return
	}
	a.mu.Lock()
	p := a.st.Pairing
	a.st.Unpaired()
	a.save()
	a.mu.Unlock()
	a.kick()
	a.stopBlink()
	if p != nil {
		go func() {
			if hc, err := receiver.Client(p.CA, 15*time.Second); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				receiver.Unpair(ctx, hc, p, a.host, version)
			}
		}()
	}
	call(pDestroyWindow, w.hwnd)
	a.refresh()
	a.showPair()
}

func (a *app) showMsg(seq int64) {
	a.mu.Lock()
	m := a.st.Find(seq)
	a.mu.Unlock()
	if m == nil {
		return
	}
	w := a.newWin("msg", "Coremon", 460, 332, true)
	w.sub, w.level, w.seq = time.Unix(m.At, 0).Format("Monday 2 January 2006, 15:04"), m.Level, seq
	a.ctl(w, idTitle, "STATIC", m.Title, ssNoPrefix, 0, 20, 80, 420, 40, a.bold)
	body := strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n", "\r\n")
	a.ctl(w, idBody, "EDIT", body, esMultiline|esReadOnly|esAutoVScroll|wsVScroll|wsTabStop, wsExClientEdge, 20, 124, 420, 150, a.font)
	a.ctl(w, idOpen, "BUTTON", "Open in Coremon", wsTabStop, 0, 20, 288, 140, 30, a.font)
	d := a.ctl(w, idDismiss, "BUTTON", "Dismiss", wsTabStop|bsDefPush, 0, 254, 288, 90, 30, a.font)
	a.ctl(w, idCancel, "BUTTON", "Close", wsTabStop, 0, 350, 288, 90, 30, a.font)
	a.show(w, d)
}

// ---- self-update ----

type updStep struct {
	offer *receiver.Offer
	body  []byte
	err   error
	stage string // checked or downloaded
}

var pendingUpd *updStep

func (a *app) setUpd(busy bool, msg string) {
	a.mu.Lock()
	a.updating, a.updMsg = busy, msg
	a.mu.Unlock()
	for _, k := range []string{"status", "settings"} {
		if w := a.find(k); w != nil {
			w.err = false
			a.fillStatus(w)
		}
	}
}

func (a *app) checkUpdate() {
	a.mu.Lock()
	p := a.st.Pairing
	a.mu.Unlock()
	if p == nil {
		return
	}
	a.setUpd(true, "Checking for updates…")
	go func() {
		st := &updStep{stage: "checked"}
		hc, err := receiver.Client(p.CA, 20*time.Second)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			st.offer, err = receiver.CheckUpdate(ctx, hc, p, a.host, version)
			cancel()
		}
		st.err = err
		a.mu.Lock()
		pendingUpd = st
		a.mu.Unlock()
		postMsg(a.hwnd, wmUpdate, 0, 0)
	}()
}

// releasePub is the release key built into this exe, never one from a master.
func (a *app) releasePub() ed25519.PublicKey {
	k := releaseKey
	if k == "" {
		return nil
	}
	if pub, err := sign.ParsePublic(k); err == nil {
		return pub
	}
	if b, err := base64.StdEncoding.DecodeString(k); err == nil && len(b) == ed25519.PublicKeySize {
		return b
	}
	return nil
}

func (a *app) updateStep() {
	a.mu.Lock()
	st := pendingUpd
	pendingUpd = nil
	a.mu.Unlock()
	if st == nil {
		return
	}
	owner := uintptr(0)
	for _, k := range []string{"status", "settings"} {
		if w := a.find(k); w != nil {
			owner = w.hwnd
		}
	}
	fail := func(err error) {
		a.setUpd(false, "")
		messageBox(owner, "The update did not work: "+err.Error(), "Coremon Receiver", mbIconErr)
	}
	switch st.stage {
	case "checked":
		if st.err != nil {
			fail(st.err)
			return
		}
		if st.offer == nil || !receiver.Newer(st.offer.Version, version) {
			a.setUpd(false, "")
			messageBox(owner, "You have the newest version, "+version+".", "Coremon Receiver", 0x40)
			return
		}
		a.mu.Lock()
		a.latest = st.offer.Version
		a.mu.Unlock()
		if messageBox(owner, fmt.Sprintf("Install Coremon Receiver %s? It is downloaded, checked and the Receiver restarts.", st.offer.Version), "Coremon Receiver", mbYesNo|mbIconQ) != idYes {
			a.setUpd(false, "")
			return
		}
		a.setUpd(true, "Downloading "+st.offer.Version+"…")
		o, pub, exe := st.offer, a.releasePub(), a.exe
		go func() {
			res := &updStep{stage: "downloaded", offer: o}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			res.body, res.err = receiver.Download(ctx, o, pub)
			if res.err == nil {
				if exe == "" {
					res.err = errors.New("cannot find the Receiver's own file")
				} else {
					res.err = receiver.Replace(exe, res.body)
				}
			}
			a.mu.Lock()
			pendingUpd = res
			a.mu.Unlock()
			postMsg(a.hwnd, wmUpdate, 0, 0)
		}()
	case "downloaded":
		if st.err != nil {
			fail(st.err)
			return
		}
		exe := a.exe
		a.updRes = func() { exec.Command(exe, "--updated").Start() }
		call(pPostQuitMessage, 0)
	}
}

// ---- connection ----

func (a *app) save() {
	if err := a.st.Save(a.path); err != nil {
		a.lastErr = "cannot save: " + err.Error()
	}
}

func (a *app) kick() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.mu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *app) setConn(on bool, e string) {
	a.mu.Lock()
	changed := a.connected != on || a.lastErr != e
	a.connected, a.lastErr = on, e
	a.mu.Unlock()
	if changed {
		postMsg(a.hwnd, wmState, 0, 0)
	}
}

func (a *app) pollLoop() {
	backoff := 2 * time.Second
	quick := true
	var hc *http.Client
	var hcFor *receiver.Pairing
	for {
		ctx, cancel := context.WithCancel(context.Background())
		a.mu.Lock()
		p, after := a.st.Pairing, a.st.After
		a.cancel = cancel
		a.mu.Unlock()
		if p == nil {
			a.setConn(false, "")
			select {
			case <-a.wake:
			case <-ctx.Done():
			}
			cancel()
			continue
		}
		if hcFor != p {
			c, err := receiver.Client(p.CA, 75*time.Second)
			if err != nil {
				a.setConn(false, err.Error())
				cancel()
				a.sleep(time.Minute)
				continue
			}
			hc, hcFor = c, p
		}
		res, err := receiver.Poll(ctx, hc, p, after, quick, a.host, version)
		stopped := ctx.Err() != nil
		cancel()
		quick = err != nil || stopped
		switch {
		case stopped:
		case errors.Is(err, receiver.ErrUnpaired):
			a.mu.Lock()
			if a.st.Pairing == p {
				a.st.Unpaired()
				a.save()
			}
			a.mu.Unlock()
			a.setConn(false, "")
			postMsg(a.hwnd, wmUnpaired, 0, 0)
		case err != nil:
			a.setConn(false, err.Error())
			a.sleep(backoff)
			backoff = min(backoff*2, time.Minute)
		default:
			backoff = 2 * time.Second
			a.mu.Lock()
			var fresh []receiver.Msg
			if a.st.Pairing == p {
				fresh = a.st.Add(res.Msgs)
				if len(fresh) > 0 {
					a.save()
					a.fresh = append(a.fresh, fresh...)
				}
			}
			newLatest := res.Latest != a.latest
			a.latest = res.Latest
			a.mu.Unlock()
			a.setConn(true, "")
			if res.Port != 0 && time.Since(portTried) > time.Hour { // TRANSITION-8444
				portTried = time.Now()
				a.movePort(hc, p, res.Port)
			}
			if len(fresh) > 0 {
				postMsg(a.hwnd, wmNew, 0, 0)
			} else if newLatest {
				postMsg(a.hwnd, wmState, 0, 0)
			}
		}
	}
}

// TRANSITION-8444: the master still answers on the website port; move to the
// device port when the master answers there, else try again in an hour.
var portTried time.Time

func (a *app) movePort(hc *http.Client, p *receiver.Pairing, port int) {
	a.mu.Lock()
	after := a.st.After
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	addr, err := receiver.TryPort(ctx, hc, p, port, after, a.host, version)
	cancel()
	if err != nil {
		return
	}
	a.mu.Lock()
	if a.st.Pairing == p {
		np := *p
		np.Address = addr
		a.st.Pairing = &np
		a.save()
	}
	a.mu.Unlock()
}

func (a *app) sleep(d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-a.wake:
	}
}
