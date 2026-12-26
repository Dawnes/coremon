package main

// The few Win32 calls the Receiver needs, through syscall only.

import (
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")

	pRegisterClassEx         = user32.NewProc("RegisterClassExW")
	pCreateWindowEx          = user32.NewProc("CreateWindowExW")
	pDefWindowProc           = user32.NewProc("DefWindowProcW")
	pGetMessage              = user32.NewProc("GetMessageW")
	pTranslateMessage        = user32.NewProc("TranslateMessage")
	pDispatchMessage         = user32.NewProc("DispatchMessageW")
	pIsDialogMessage         = user32.NewProc("IsDialogMessageW")
	pPostMessage             = user32.NewProc("PostMessageW")
	pSendMessage             = user32.NewProc("SendMessageW")
	pPostQuitMessage         = user32.NewProc("PostQuitMessage")
	pShowWindow              = user32.NewProc("ShowWindow")
	pDestroyWindow           = user32.NewProc("DestroyWindow")
	pSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	pSetFocus                = user32.NewProc("SetFocus")
	pEnableWindow            = user32.NewProc("EnableWindow")
	pSetWindowText           = user32.NewProc("SetWindowTextW")
	pGetWindowText           = user32.NewProc("GetWindowTextW")
	pGetWindowTextLength     = user32.NewProc("GetWindowTextLengthW")
	pFindWindow              = user32.NewProc("FindWindowW")
	pGetDC                   = user32.NewProc("GetDC")
	pReleaseDC               = user32.NewProc("ReleaseDC")
	pGetWindowRect           = user32.NewProc("GetWindowRect")
	pScreenToClient          = user32.NewProc("ScreenToClient")
	pSetWindowPos            = user32.NewProc("SetWindowPos")
	pGetKeyState             = user32.NewProc("GetKeyState")
	pGetFocus                = user32.NewProc("GetFocus")
	pGetAncestor             = user32.NewProc("GetAncestor")
	pCreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	pAppendMenu              = user32.NewProc("AppendMenuW")
	pTrackPopupMenu          = user32.NewProc("TrackPopupMenu")
	pDestroyMenu             = user32.NewProc("DestroyMenu")
	pGetCursorPos            = user32.NewProc("GetCursorPos")
	pLoadCursor              = user32.NewProc("LoadCursorW")
	pCreateIconIndirect      = user32.NewProc("CreateIconIndirect")
	pMessageBox              = user32.NewProc("MessageBoxW")
	pRegisterWindowMessage   = user32.NewProc("RegisterWindowMessageW")
	pBeginPaint              = user32.NewProc("BeginPaint")
	pEndPaint                = user32.NewProc("EndPaint")
	pFillRect                = user32.NewProc("FillRect")
	pDrawText                = user32.NewProc("DrawTextW")
	pInvalidateRect          = user32.NewProc("InvalidateRect")
	pSetTimer                = user32.NewProc("SetTimer")
	pKillTimer               = user32.NewProc("KillTimer")
	pGetDpiForSystem         = user32.NewProc("GetDpiForSystem")
	pSetProcessDpiAwareness  = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetSystemMetrics        = user32.NewProc("GetSystemMetrics")
	pSystemParametersInfo    = user32.NewProc("SystemParametersInfoW")
	pAdjustWindowRectEx      = user32.NewProc("AdjustWindowRectEx")
	pGetSysColorBrush        = user32.NewProc("GetSysColorBrush")
	pDrawFocusRect           = user32.NewProc("DrawFocusRect")
	pCreateSolidBrush        = gdi32.NewProc("CreateSolidBrush")
	pCreatePen               = gdi32.NewProc("CreatePen")
	pRoundRect               = gdi32.NewProc("RoundRect")
	pEllipse                 = gdi32.NewProc("Ellipse")
	pCreateFont              = gdi32.NewProc("CreateFontW")
	pSelectObject            = gdi32.NewProc("SelectObject")
	pDeleteObject            = gdi32.NewProc("DeleteObject")
	pSetBkMode               = gdi32.NewProc("SetBkMode")
	pSetBkColor              = gdi32.NewProc("SetBkColor")
	pSetTextColor            = gdi32.NewProc("SetTextColor")
	pCreateDIBSection        = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap            = gdi32.NewProc("CreateBitmap")
	pStretchDIBits           = gdi32.NewProc("StretchDIBits")
	pShellNotifyIcon         = shell32.NewProc("Shell_NotifyIconW")
	pShellExecute            = shell32.NewProc("ShellExecuteW")
	pGetModuleHandle         = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex             = kernel32.NewProc("CreateMutexW")
	pCloseHandle             = kernel32.NewProc("CloseHandle")
	pRegOpenKeyEx            = advapi32.NewProc("RegOpenKeyExW")
	pRegSetValueEx           = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValue          = advapi32.NewProc("RegDeleteValueW")
	pRegCloseKey             = advapi32.NewProc("RegCloseKey")
	pPlaySound               = winmm.NewProc("PlaySoundW")
	pInitCommonControlsEx    = comctl32.NewProc("InitCommonControlsEx")
	pGetUserNameEx           = syscall.NewLazyDLL("secur32.dll").NewProc("GetUserNameExW")
	pGetComputerNameEx       = kernel32.NewProc("GetComputerNameExW")
	pAllowSetForegroundWindw = user32.NewProc("AllowSetForegroundWindow")
)

const (
	wmNull          = 0x0000
	wmDestroy       = 0x0002
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmSetFont       = 0x0030
	wmSetIcon       = 0x0080
	wmCommand       = 0x0111
	wmTimer         = 0x0113
	wmCtlColorEdit  = 0x0133
	wmCtlColorStat  = 0x0138
	wmCtlColorBtn   = 0x0135
	wmDrawItem      = 0x002B
	wmPrintClient   = 0x0318
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B
	wmApp           = 0x8000

	wsOverlapped     = 0x00000000
	wsCaption        = 0x00C00000
	wsSysMenu        = 0x00080000
	wsMinimizeBox    = 0x00020000
	wsVisible        = 0x10000000
	wsChild          = 0x40000000
	wsTabStop        = 0x00010000
	wsVScroll        = 0x00200000
	wsExControlParnt = 0x00010000
	wsExClientEdge   = 0x00000200

	esAutoHScroll = 0x0080
	esAutoVScroll = 0x0040
	esMultiline   = 0x0004
	esReadOnly    = 0x0800
	esUppercase   = 0x0008
	emSetCueBnr   = 0x1501
	emSetSel      = 0x00B1
	bsDefPush     = 0x0001
	bsOwnerDraw   = 0x000B
	odsSelected   = 0x0001
	odsDisabled   = 0x0004
	odsFocus      = 0x0010
	ssNoPrefix    = 0x0080
	ssCenter      = 0x0001
	ssEndEllipsis = 0x4000

	idOK     = 1
	idCancel = 2
	idYes    = 6

	swHide       = 0
	swShowNormal = 1
	swShow       = 5

	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetVersion = 4
	nifMsg        = 0x1
	nifIcon       = 0x2
	nifTip        = 0x4
	nifInfo       = 0x10
	nifShowTip    = 0x80
	niifUser      = 0x4
	niifNoSound   = 0x10
	niifLargeIcon = 0x20
	ninSelect     = 0x400
	ninKeySelect  = 0x401
	ninBalloonClk = 0x405

	cbsDropList  = 0x0003
	cbAddString  = 0x0143
	cbGetCurSel  = 0x0147
	cbSetCurSel  = 0x014E
	cbnSelChange = 1
	bsAutoCheck  = 0x0003
	bmGetCheck   = 0x00F0
	bmSetCheck   = 0x00F1
	ssEtchedHorz = 0x0010

	wsBorder        = 0x00800000
	lbsNotify       = 0x0001
	lbsOwnerDraw    = 0x0010
	lbsHasStrings   = 0x0040
	lbsNoIntegral   = 0x0100
	lbAddString     = 0x0180
	lbResetContent  = 0x0184
	lbSetCurSel     = 0x0186
	lbGetCurSel     = 0x0188
	lbSetItemHeight = 0x01A0
	lbnSelChange    = 1
	odtListBox      = 2

	swpNoSize     = 0x0001
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	mfString    = 0x0000
	mfGrayed    = 0x0001
	mfSeparator = 0x0800
	tpmRightBtn = 0x0002
	tpmReturn   = 0x0100
	tpmNoNotify = 0x0080
	tpmBottom   = 0x0020

	mbYesNo   = 0x04
	mbIconQ   = 0x20
	mbIconErr = 0x10

	dtLeft      = 0x0000
	dtSingle    = 0x0020
	dtVCenter   = 0x0004
	dtNoPrefix  = 0x0800
	dtEndEllips = 0x8000
	dtWordBreak = 0x0010
	dtCenter    = 0x0001
	dtCalcRect  = 0x0400

	smCxIcon   = 11
	smCxSmIcon = 49
	gaRoot     = 2
)

type point struct{ x, y int32 }

type rect struct{ l, t, r, b int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type guid struct {
	d1     uint32
	d2, d3 uint16
	d4     [8]byte
}

type notifyIconData struct {
	size        uint32
	wnd         uintptr
	id          uint32
	flags       uint32
	callbackMsg uint32
	icon        uintptr
	tip         [128]uint16
	state       uint32
	stateMask   uint32
	info        [256]uint16
	version     uint32
	infoTitle   [64]uint16
	infoFlags   uint32
	guidItem    guid
	balloonIcon uintptr
}

type iconInfo struct {
	isIcon   int32
	xHot     uint32
	yHot     uint32
	mask     uintptr
	colorBmp uintptr
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type bitmapInfo struct {
	header bitmapInfoHeader
	colors [1]uint32
}

type paintStruct struct {
	hdc      uintptr
	erase    int32
	paint    rect
	restore  int32
	incUpd   int32
	reserved [32]byte
}

type drawItem struct {
	ctlType, ctlID, itemID, action, state uint32
	item, hdc                             uintptr
	rc                                    rect
	data                                  uintptr
}

// roundBox fills a rounded rectangle with a 1-pixel border.
func roundBox(hdc uintptr, r rect, fill, border rgb, radius int) {
	br := call(pCreateSolidBrush, colorRef(fill))
	pen := call(pCreatePen, 0, 1, colorRef(border))
	ob, op := call(pSelectObject, hdc, br), call(pSelectObject, hdc, pen)
	call(pRoundRect, hdc, uintptr(r.l), uintptr(r.t), uintptr(r.r), uintptr(r.b), uintptr(radius), uintptr(radius))
	call(pSelectObject, hdc, ob)
	call(pSelectObject, hdc, op)
	call(pDeleteObject, br)
	call(pDeleteObject, pen)
}

func disc(hdc uintptr, r rect, fill rgb) {
	br := call(pCreateSolidBrush, colorRef(fill))
	pen := call(pCreatePen, 0, 1, colorRef(fill))
	ob, op := call(pSelectObject, hdc, br), call(pSelectObject, hdc, pen)
	call(pEllipse, hdc, uintptr(r.l), uintptr(r.t), uintptr(r.r), uintptr(r.b))
	call(pSelectObject, hdc, ob)
	call(pSelectObject, hdc, op)
	call(pDeleteObject, br)
	call(pDeleteObject, pen)
}

type initCtrls struct {
	size uint32
	icc  uint32
}

func call(p *syscall.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

// u16 makes a Windows string; NULs, which Windows cannot carry, are dropped.
func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

func up(s string) uintptr { return uintptr(unsafe.Pointer(u16(s))) }

func loword(v uintptr) int { return int(v & 0xffff) }

func hiword(v uintptr) int { return int(v >> 16 & 0xffff) }

func colorRef(c rgb) uintptr { return uintptr(uint32(c.r) | uint32(c.g)<<8 | uint32(c.b)<<16) }

func windowText(h uintptr) string {
	n := call(pGetWindowTextLength, h)
	buf := make([]uint16, n+1)
	call(pGetWindowText, h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func setText(h uintptr, s string) { call(pSetWindowText, h, up(s)) }

func sendMsg(h uintptr, m uint32, w, l uintptr) uintptr {
	return call(pSendMessage, h, uintptr(m), w, l)
}

func postMsg(h uintptr, m uint32, w, l uintptr) { call(pPostMessage, h, uintptr(m), w, l) }

// makeIcon turns BGRA pixels (straight alpha) into an icon handle.
func makeIcon(px []byte, size int) uintptr {
	bi := bitmapInfo{header: bitmapInfoHeader{size: 40, width: int32(size), height: -int32(size), planes: 1, bitCount: 32}}
	var bits unsafe.Pointer
	color := call(pCreateDIBSection, 0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color == 0 {
		return 0
	}
	copy(unsafe.Slice((*byte)(bits), len(px)), px)
	mask := call(pCreateBitmap, uintptr(size), uintptr(size), 1, 1, uintptr(unsafe.Pointer(&make([]byte, (size+15)/16*2*size)[0])))
	ii := iconInfo{isIcon: 1, mask: mask, colorBmp: color}
	h := call(pCreateIconIndirect, uintptr(unsafe.Pointer(&ii)))
	call(pDeleteObject, color)
	call(pDeleteObject, mask)
	return h
}

// blit draws opaque BGRX pixels at x, y.
func blit(hdc uintptr, px []byte, size, x, y int) {
	bi := bitmapInfo{header: bitmapInfoHeader{size: 40, width: int32(size), height: -int32(size), planes: 1, bitCount: 32}}
	call(pStretchDIBits, hdc, uintptr(x), uintptr(y), uintptr(size), uintptr(size), 0, 0, uintptr(size), uintptr(size),
		uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&bi)), 0, 0x00CC0020)
}

func messageBox(owner uintptr, text, title string, flags uintptr) int {
	return int(call(pMessageBox, owner, up(text), up(title), flags))
}

func openURL(u string) {
	if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
		call(pShellExecute, 0, up("open"), up(u), 0, 0, swShowNormal)
	}
}

func nameEx(p *syscall.LazyProc, format uintptr) string {
	buf := make([]uint16, 256)
	n := uint32(len(buf))
	if r, _, _ := p.Call(format, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// setAutostart adds or removes the Receiver in the user's Run key.
func setAutostart(on bool, exe string) {
	var k uintptr
	if call(pRegOpenKeyEx, 0x80000001, up(runKey), 0, 0x0002|0x0001, uintptr(unsafe.Pointer(&k))) != 0 {
		return
	}
	defer call(pRegCloseKey, k)
	if !on {
		call(pRegDeleteValue, k, up("Coremon Receiver"))
		return
	}
	v, _ := syscall.UTF16FromString(`"` + exe + `"`)
	call(pRegSetValueEx, k, up("Coremon Receiver"), 0, 1, uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2))
}

// playSound plays a Windows sound by its alias, without waiting.
func playSound(alias string) {
	call(pPlaySound, up(alias), 0, 0x00010000|0x0001|0x0002)
}

// pcName is the computer's name; userName the Windows sign-in (DOMAIN\user).
func pcName() string { return nameEx(pGetComputerNameEx, 1) } // ComputerNameDnsHostname

func userName() string { return nameEx(pGetUserNameEx, 2) } // NameSamCompatible
