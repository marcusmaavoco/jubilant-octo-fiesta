//go:build windows

package main

import (
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The launcher's window, in dark colours: a header, the log of what it did,
// and under it what it is doing now, with a progress bar. The same space holds the two buttons
// that ask which Java to use, and the Close button after an error.
//
// The window and its controls belong to the main thread, which runs the
// message loop; the launcher's work runs in another goroutine and reaches
// the window through SendMessage (guiView), so every change happens on the
// main thread, in order. What goes with a message travels in gui.inbox.
//
// Classic Windows controls have no dark style, so the log, the buttons and
// the progress bar are drawn here; the title bar and the log's scroll bar
// use Windows' own dark style (Windows 10 1809 and later).
//
// Minimizing the window, or the game starting, hides it in the tray
// (tray_windows.go). Closing it while Bolt runs asks first, because closing
// the launcher closes Bolt, RuneLite and the game.

func init() {
	// Windows sends a window's messages to the thread that created it.
	runtime.LockOSThread()
}

// boltStarted is set once Bolt is running: from then on, closing the window
// closes the game too, so it asks first.
var boltStarted atomic.Bool

// Layout, in pixels at 96 DPI (100%); scaled by px().
const (
	clientW = 540
	clientH = 420
	margin  = 20
	headerH = 72
	logTop  = 80
	logH    = 248
	lowTop  = logTop + logH + 10 // the status, choice or Close area

	markX   = 2   // in the log: the √, •, ? or × mark
	labelX  = 22  // the label: "Bolt"
	detailX = 108 // the detail: "ready"
)

// Window messages from the launcher's goroutine to the window.
const (
	msgLine     = 0x8000 + 2 // WM_APP+2; inbox: uiLine
	msgStatus   = 0x8000 + 3 // inbox: statusUpdate
	msgAskJava  = 0x8000 + 4 // inbox: javaQuestion
	msgToTray   = 0x8000 + 5
	msgFinished = 0x8000 + 6 // wParam: 1 after an error
)

// Control IDs.
const (
	idLog = 100 + iota
	idStatus
	idBundled
	idInstalled
	idClose
)

type statusUpdate struct {
	text        string
	done, total int64
}

type javaQuestion struct{ bundled, installed, installedHome string }

// gui is the window's state. Only the main thread touches it, except
// javaAnswer.
var gui struct {
	hwnd                         uintptr
	log, status                  uintptr
	bundled, installed, closeBtn uintptr
	dpi                          int
	fNormal, fBold, fTitle       uintptr
	fSymbol, fSmall              uintptr
	icon                         uintptr // header icon, 32 px at 100%
	smallIcon                    uintptr // tray icon
	lines                        []uiLine
	heights                      []int // of each line, in pixels
	statusText                   string
	barMode                      int // barNone, barMarquee, barPercent
	barPos                       int // barPercent: 0-1000; barMarquee: animation phase
	bgBrush                      uintptr
	buttons                      map[uintptr]buttonText // by control ID
	failed                       bool
	inbox                        chan any  // a message's content, from send
	javaAnswer                   chan bool // the Java choice, to askJava
}

const (
	barNone = iota
	barMarquee
	barPercent
)

// Colours: COLORREF, 0x00BBGGRR.
const (
	colBg        = 0x1e1e1e
	colText      = 0xe8e8e8
	colDim       = 0x9e9e9e
	colGreen     = 0x6bc94e // #4ec96b
	colAmber     = 0x3da3e8 // #e8a33d
	colAccent    = 0xffa34a // #4aa3ff
	colRed       = 0x6b6bff // #ff6b6b
	colErrText   = 0xb8b8f2 // #f2b8b8
	colRule      = 0x3a3a3a
	colTrack     = 0x3a3a3a
	colBtn       = 0x2d2d2d
	colBtnDown   = 0x404040
	colBtnBorder = 0x505050
)

type buttonText struct{ title, note string }

const timerMarquee = 1

// guiView sends what the launcher shows to the window.
type guiView struct{}

// send hands content to the window with msg and waits until the window has
// dealt with it.
func send(msg uintptr, content any) {
	gui.inbox <- content
	procSendMessageW.Call(gui.hwnd, msg, 0, 0)
}

func (guiView) line(l uiLine) { send(msgLine, l) }

func (guiView) status(text string, done, total int64) {
	send(msgStatus, statusUpdate{text, done, total})
}

func (guiView) askJava(bundled, installed, installedHome string) bool {
	send(msgAskJava, javaQuestion{bundled, installed, installedHome})
	return <-gui.javaAnswer
}

// toTray hides the window in the tray.
func toTray() { procSendMessageW.Call(gui.hwnd, msgToTray, 0, 0) }

// finish tells the window the launcher is done: after an error it stays open
// to show it; otherwise it closes, and the program ends.
func finish(failed bool) {
	var f uintptr
	if failed {
		f = 1
	}
	procSendMessageW.Call(gui.hwnd, msgFinished, f, 0)
}

// openWindow creates the window and shows it.
func openWindow() error {
	icc := struct{ size, icc uint32 }{8, 0x4000} // ICC_STANDARD_CLASSES
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))

	instance, _, _ := procGetModuleHandleW.Call(0)
	className := utf16(appName + "-window")
	cursor, _, _ := procLoadCursorW.Call(0, 32512) // IDC_ARROW
	gui.bgBrush, _, _ = procCreateSolidBrush.Call(colBg)
	wc := wndClassEx{
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     instance,
		HIcon:         loadIcon(instance, 32),
		HIconSm:       loadIcon(instance, 16),
		HCursor:       cursor,
		HbrBackground: gui.bgBrush,
		LpszClassName: className,
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return err
	}
	gui.inbox = make(chan any, 1)
	gui.javaAnswer = make(chan bool, 1)

	const style = 0x00C00000 | 0x00080000 | 0x00020000 | 0x02000000 // CAPTION | SYSMENU | MINIMIZEBOX | CLIPCHILDREN
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16(appName))), style,
		0x80000000, 0x80000000, 100, 100, // CW_USEDEFAULT; sized in WM_CREATE
		0, 0, instance, 0)
	if hwnd == 0 {
		return err
	}
	procShowWindow.Call(hwnd, windows.SW_SHOWNORMAL)
	procUpdateWindow.Call(hwnd)
	return nil
}

// messageLoop runs until the window is gone.
func messageLoop() {
	var m winMsg
	for {
		if r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		// Tab and Space between the buttons.
		if r, _, _ := procIsDialogMessageW.Call(gui.hwnd, uintptr(unsafe.Pointer(&m))); r != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// messageBox shows an error when there is no window to show it in.
func messageBox(text string) {
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(utf16(text))), uintptr(unsafe.Pointer(utf16(appName))), 0x10) // MB_ICONERROR
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case 0x0001: // WM_CREATE
		gui.hwnd = hwnd
		onCreate(hwnd)
		return 0

	case 0x000F: // WM_PAINT
		paintHeader(hwnd)
		return 0

	case 0x0138, 0x0135, 0x0134: // WM_CTLCOLORSTATIC, WM_CTLCOLORBTN, WM_CTLCOLORLISTBOX
		procSetBkColor.Call(wParam, colBg) // opaque: changed text replaces the old
		procSetTextColor.Call(wParam, colDim)
		return gui.bgBrush

	case 0x0113: // WM_TIMER: the progress bar's activity animation
		if wParam == timerMarquee {
			gui.barPos = (gui.barPos + 12) % 1000
			invalidateBar()
		}
		return 0

	// lParam of WM_MEASUREITEM, WM_DRAWITEM and WM_DPICHANGED points to
	// memory Windows owns: go vet's unsafeptr warning about them is expected.
	case 0x002C: // WM_MEASUREITEM
		mi := (*measureItemStruct)(unsafe.Pointer(lParam))
		if mi.CtlID == idLog {
			if i := int(mi.ItemData); i < len(gui.lines) {
				mi.ItemHeight = uint32(measureLine(i))
			}
			return 1
		}

	case 0x002B: // WM_DRAWITEM
		di := (*drawItemStruct)(unsafe.Pointer(lParam))
		switch {
		case di.CtlID == idLog:
			drawLine(di)
			return 1
		case gui.buttons[uintptr(di.CtlID)] != (buttonText{}):
			drawButton(di)
			return 1
		}

	case 0x0111: // WM_COMMAND
		switch wParam & 0xffff {
		case idBundled, idInstalled:
			showChoice(false)
			gui.javaAnswer <- wParam&0xffff == idInstalled
		case idClose:
			procDestroyWindow.Call(hwnd)
		}
		return 0

	case 0x0005: // WM_SIZE
		if wParam == 1 { // SIZE_MINIMIZED: to the tray instead of the taskbar
			hideToTray()
		}
		return 0

	case 0x02E0: // WM_DPICHANGED
		gui.dpi = int(wParam & 0xffff)
		r := (*rect)(unsafe.Pointer(lParam))
		procSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top),
			uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x0014) // NOZORDER | NOACTIVATE
		makeFonts()
		placeControls()
		for i := range gui.lines {
			procSendMessageW.Call(gui.log, 0x01A0, uintptr(i), uintptr(measureLine(i))) // LB_SETITEMHEIGHT
		}
		scrollToEnd()
		procInvalidateRect.Call(hwnd, 0, 1)
		return 0

	case 0x0010: // WM_CLOSE
		if boltStarted.Load() && !gui.failed && !confirm("Close Bolt, RuneLite and the game?") {
			return 0
		}
		procDestroyWindow.Call(hwnd)
		return 0

	case 0x0002: // WM_DESTROY
		removeTray()
		procPostQuitMessage.Call(0)
		return 0

	case msgLine:
		addLine((<-gui.inbox).(uiLine))
		return 0

	case msgStatus:
		u := (<-gui.inbox).(statusUpdate)
		setStatus(u.text, u.done, u.total)
		return 0

	case msgAskJava:
		askJava((<-gui.inbox).(javaQuestion))
		return 0

	case msgToTray:
		hideToTray()
		return 0

	case msgFinished:
		if wParam == 0 {
			procDestroyWindow.Call(hwnd)
			return 0
		}
		gui.failed = true
		showChoice(false)
		setStatus("", -1, 0)
		procShowWindow.Call(gui.closeBtn, windows.SW_SHOW)
		showWindow()
		procSetFocus.Call(gui.closeBtn)
		return 0

	case wmTrayCallback:
		trayEvent(hwnd, lParam)
		return 0
	}
	if trayTaskbarCreated != 0 && msg == trayTaskbarCreated {
		trayReAdd()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func onCreate(hwnd uintptr) {
	gui.dpi = 96
	if procGetDpiForWindow.Find() == nil { // Windows 10 1607 and later
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d != 0 {
			gui.dpi = int(d)
		}
	}
	// Dark title bar: attribute 20 (DWMWA_USE_IMMERSIVE_DARK_MODE), or 19
	// before Windows 10 20H1.
	dark := int32(1)
	if procDwmSetWindowAttribute.Find() == nil {
		if r, _, _ := procDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4); r != 0 {
			procDwmSetWindowAttribute.Call(hwnd, 19, uintptr(unsafe.Pointer(&dark)), 4)
		}
	}
	gui.buttons = map[uintptr]buttonText{idClose: {title: "Close"}}

	instance, _, _ := procGetModuleHandleW.Call(0)
	child := func(class, text string, style, id uintptr) uintptr {
		h, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16(class))),
			uintptr(unsafe.Pointer(utf16(text))), 0x40000000|style, // WS_CHILD
			0, 0, 0, 0, hwnd, id, instance, 0)
		return h
	}
	const visible, tabstop = 0x10000000, 0x00010000
	// Owner-drawn, variable height, nothing to select, scroll bar.
	gui.log = child("LISTBOX", "", visible|0x0020|0x0100|0x4000|0x00200000, idLog)
	gui.status = child("STATIC", "", 0x0080|0x4000, idStatus)    // NOPREFIX | ENDELLIPSIS
	gui.bundled = child("BUTTON", "", tabstop|0x000B, idBundled) // BS_OWNERDRAW
	gui.installed = child("BUTTON", "", tabstop|0x000B, idInstalled)
	gui.closeBtn = child("BUTTON", "Close", tabstop|0x000B, idClose)
	if procSetWindowTheme.Find() == nil { // dark scroll bar
		procSetWindowTheme.Call(gui.log, uintptr(unsafe.Pointer(utf16("DarkMode_Explorer"))), 0)
	}

	makeFonts()
	placeControls()
	if name, err := windows.UTF16PtrFromString("TaskbarCreated"); err == nil {
		trayTaskbarCreated, _, _ = procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(name)))
	}
}

func px(v int) int { return v * gui.dpi / 96 }

func makeFonts() {
	for _, f := range []uintptr{gui.fNormal, gui.fBold, gui.fTitle, gui.fSymbol, gui.fSmall} {
		if f != 0 {
			procDeleteObject.Call(f)
		}
	}
	font := func(pt, weight int, face string) uintptr {
		h, _, _ := procCreateFontW.Call(uintptr(-(pt * gui.dpi / 72)), 0, 0, 0, uintptr(weight),
			0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16(face)))) // DEFAULT_CHARSET, CLEARTYPE_QUALITY
		return h
	}
	gui.fNormal = font(10, 400, "Segoe UI")
	gui.fBold = font(10, 600, "Segoe UI")
	gui.fSmall = font(9, 400, "Segoe UI")
	gui.fTitle = font(15, 600, "Segoe UI")
	gui.fSymbol = font(10, 700, "Segoe UI Symbol")
	for _, h := range []uintptr{gui.status, gui.bundled, gui.installed, gui.closeBtn} {
		procSendMessageW.Call(h, 0x0030, gui.fNormal, 1) // WM_SETFONT
	}
	instance, _, _ := procGetModuleHandleW.Call(0)
	gui.icon = loadIcon(instance, px(32))
	gui.smallIcon = loadIcon(instance, 0)
}

// placeControls sizes the window for the DPI and places the controls.
func placeControls() {
	r := rect{0, 0, int32(px(clientW)), int32(px(clientH))}
	const style, exStyle = 0x00C00000 | 0x00080000 | 0x00020000, 0
	if procAdjustWindowRectExForDpi.Find() == nil {
		procAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&r)), style, 0, exStyle, uintptr(gui.dpi))
	} else {
		procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, exStyle)
	}
	procSetWindowPos.Call(gui.hwnd, 0, 0, 0, uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x0016) // NOMOVE | NOZORDER | NOACTIVATE

	place := func(h uintptr, x, y, w, hgt int) {
		procMoveWindow.Call(h, uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(hgt)), 1)
	}
	inner := clientW - 2*margin
	half := (inner - 12) / 2
	place(gui.log, margin, logTop, inner, logH)
	place(gui.status, margin, lowTop+4, inner, 22)
	place(gui.bundled, margin, lowTop, half, 70)
	place(gui.installed, margin+half+12, lowTop, half, 70)
	place(gui.closeBtn, clientW-margin-100, clientH-margin-32, 100, 32)
}

func paintHeader(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	procDrawIconEx.Call(hdc, uintptr(px(margin)), uintptr(px(18)), gui.icon, uintptr(px(32)), uintptr(px(32)), 0, 0, 3) // DI_NORMAL
	procSetBkMode.Call(hdc, 1)
	textAt(hdc, gui.fTitle, colText, appName, rect{int32(px(64)), int32(px(12)), int32(px(clientW - margin)), int32(px(40))}, 0x20|0x800)
	textAt(hdc, gui.fSmall, colDim, "Portable launcher for Bolt and RuneLite  ·  "+version,
		rect{int32(px(64)), int32(px(40)), int32(px(clientW - margin)), int32(px(60))}, 0x20|0x800)
	rule := rect{int32(px(margin)), int32(px(headerH)), int32(px(clientW - margin)), int32(px(headerH) + 1)}
	fillRect(hdc, rule, colRule)
	paintBar(hdc)
}

// barRect is where the progress bar goes, under the status text.
func barRect() rect {
	return rect{int32(px(margin)), int32(px(lowTop + 32)), int32(px(clientW - margin)), int32(px(lowTop + 38))}
}

func invalidateBar() {
	r := barRect()
	procInvalidateRect.Call(gui.hwnd, uintptr(unsafe.Pointer(&r)), 0)
}

func paintBar(hdc uintptr) {
	r := barRect()
	if gui.barMode == barNone {
		fillRect(hdc, r, colBg)
		return
	}
	fillRect(hdc, r, colTrack)
	w := r.Right - r.Left
	fill := r
	if gui.barMode == barPercent {
		fill.Right = r.Left + w*int32(gui.barPos)/1000
	} else { // a segment a quarter of the bar wide, sliding across
		seg := w / 4
		left := r.Left - seg + (w+seg)*int32(gui.barPos)/1000
		fill.Left, fill.Right = max(left, r.Left), min(left+seg, r.Right)
	}
	if fill.Right > fill.Left {
		fillRect(hdc, fill, colAccent)
	}
}

func fillRect(hdc uintptr, r rect, color uint32) {
	brush, _, _ := procCreateSolidBrush.Call(uintptr(color))
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), brush)
	procDeleteObject.Call(brush)
}

// drawButton draws a button: a rounded box with its title, and a note under
// it if it has one. Pressed: lighter; keyboard focus: an accent border.
func drawButton(di *drawItemStruct) {
	b := gui.buttons[uintptr(di.CtlID)]
	hdc, r := di.HDC, di.RcItem
	fillRect(hdc, r, colBg)
	face, border := uint32(colBtn), uint32(colBtnBorder)
	if di.ItemState&0x0001 != 0 { // ODS_SELECTED
		face = colBtnDown
	}
	if di.ItemState&0x0010 != 0 { // ODS_FOCUS
		border = colAccent
	}
	pen, _, _ := procCreatePen.Call(0, uintptr(max(1, px(1))), uintptr(border))
	brush, _, _ := procCreateSolidBrush.Call(uintptr(face))
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	radius := uintptr(px(8))
	procRoundRect.Call(hdc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), radius, radius)
	procSelectObject.Call(hdc, oldPen)
	procSelectObject.Call(hdc, oldBrush)
	procDeleteObject.Call(pen)
	procDeleteObject.Call(brush)

	procSetBkMode.Call(hdc, 1)
	if b.note == "" {
		textAt(hdc, gui.fNormal, colText, b.title, r, 0x0001|0x0004|dtOneLine) // CENTER | VCENTER
		return
	}
	pad := int32(px(12))
	in := rect{r.Left + pad, r.Top + int32(px(9)), r.Right - pad, r.Bottom - int32(px(6))}
	h := textAt(hdc, gui.fBold, colText, b.title, in, dtOneLine)
	in.Top += int32(h + px(2))
	textAt(hdc, gui.fSmall, colDim, b.note, in, dtWrap|0x8000) // END_ELLIPSIS
}

// textAt draws s in r and returns the height it took (DT_CALCRECT in flags:
// measures only).
func textAt(hdc, font uintptr, color uint32, s string, r rect, flags uintptr) int {
	old, _, _ := procSelectObject.Call(hdc, font)
	defer procSelectObject.Call(hdc, old)
	procSetTextColor.Call(hdc, uintptr(color))
	u := windows.StringToUTF16(s)
	h, _, _ := procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&r)), flags)
	return int(int32(h))
}

const (
	dtWrap    = 0x0010 | 0x0800 | 0x2000 // WORDBREAK | NOPREFIX | EDITCONTROL (breaks long paths)
	dtOneLine = 0x0020 | 0x0800 | 0x8000 // SINGLELINE | NOPREFIX | END_ELLIPSIS
	dtCalc    = 0x0400
)

func addLine(l uiLine) {
	gui.lines = append(gui.lines, l)
	gui.heights = append(gui.heights, 0)                                 // set by WM_MEASUREITEM
	procSendMessageW.Call(gui.log, 0x0180, 0, uintptr(len(gui.lines)-1)) // LB_ADDSTRING: item data = index
	scrollToEnd()
}

// scrollToEnd scrolls the log so that its last line is at the bottom.
func scrollToEnd() {
	var r rect
	procGetClientRect.Call(gui.log, uintptr(unsafe.Pointer(&r)))
	top, used := len(gui.heights), 0
	for top > 0 && used+gui.heights[top-1] <= int(r.Bottom) {
		top--
		used += gui.heights[top]
	}
	if top == len(gui.heights) && top > 0 {
		top-- // the last line alone is taller than the log
	}
	procSendMessageW.Call(gui.log, 0x0197, uintptr(top), 0) // LB_SETTOPINDEX
}

// lineLayout gives a log line's font, colour, left edge and top padding.
func lineLayout(l uiLine) (font uintptr, color uint32, x, pad int) {
	switch l.kind {
	case lineSection:
		return gui.fBold, colText, 0, 12
	case lineMore:
		return gui.fSmall, colDim, detailX, 0
	case lineError:
		if l.label != "" {
			return gui.fBold, colRed, labelX, 12
		}
		return gui.fNormal, colErrText, labelX, 0
	case lineAsk:
		return gui.fBold, colText, labelX, 8
	}
	return gui.fNormal, colText, detailX, 2
}

func lineText(l uiLine) string {
	if l.kind == lineError && l.label != "" {
		return l.label
	}
	if l.text == "" {
		return " "
	}
	return l.text
}

// measureLine returns the height of log line i, its text wrapped to the
// width of the log.
func measureLine(i int) int {
	l := gui.lines[i]
	font, _, x, pad := lineLayout(l)
	hdc, _, _ := procGetDC.Call(gui.log)
	defer procReleaseDC.Call(gui.log, hdc)
	sb, _, _ := procGetSystemMetrics.Call(2) // SM_CXVSCROLL
	r := rect{0, 0, int32(px(clientW-2*margin-x) - int(sb)), 0}
	h := px(pad) + textAt(hdc, font, 0, lineText(l), r, dtWrap|dtCalc) + px(2)
	gui.heights[i] = h
	return h
}

func drawLine(di *drawItemStruct) {
	if int(di.ItemID) >= len(gui.lines) {
		return
	}
	l := gui.lines[di.ItemID]
	hdc := di.HDC
	r := di.RcItem
	fillRect(hdc, r, colBg)
	procSetBkMode.Call(hdc, 1)

	font, color, x, pad := lineLayout(l)
	top := r.Top + int32(px(pad))
	at := func(left, right int32) rect { return rect{r.Left + left, top, right, r.Bottom} }

	mark, markColor := "", uint32(0)
	switch l.kind {
	case lineOK:
		mark, markColor = "✓", colGreen
	case lineNote:
		mark, markColor = "•", colAmber
	case lineAsk:
		mark, markColor = "?", colAccent
	case lineError:
		if l.label != "" {
			mark, markColor = "✕", colRed
		}
	}
	if mark != "" {
		textAt(hdc, gui.fSymbol, markColor, mark, at(int32(px(markX)), r.Right), dtOneLine)
	}
	if l.kind == lineOK || l.kind == lineNote {
		textAt(hdc, gui.fBold, colText, l.label, at(int32(px(labelX)), r.Left+int32(px(detailX-6))), dtOneLine)
	}
	textAt(hdc, font, color, lineText(l), at(int32(px(x)), r.Right), dtWrap)
}

func setStatus(text string, done, total int64) {
	if text != gui.statusText {
		gui.statusText = text
		procSetWindowTextW.Call(gui.status, uintptr(unsafe.Pointer(utf16(text))))
	}
	show := windows.SW_HIDE
	if text != "" {
		show = windows.SW_SHOW
	}
	procShowWindow.Call(gui.status, uintptr(show))

	mode := barPercent
	switch {
	case done < 0:
		mode = barNone
	case total <= 0:
		mode = barMarquee
	}
	if mode != gui.barMode {
		if mode == barMarquee {
			procSetTimer.Call(gui.hwnd, timerMarquee, 16, 0)
		} else if gui.barMode == barMarquee {
			procKillTimer.Call(gui.hwnd, timerMarquee)
		}
		gui.barMode, gui.barPos = mode, 0
		invalidateBar()
	}
	if mode == barPercent {
		if pos := int(done * 1000 / total); pos != gui.barPos {
			gui.barPos = pos
			invalidateBar()
		}
	}
}

func askJava(q javaQuestion) {
	addLine(uiLine{kind: lineAsk, text: "Java is already installed on this PC. Which one should be used?"})
	addLine(uiLine{kind: lineMore, text: "Asked only once. To be asked again, delete .appdata\\" + appName + ".json"})
	setStatus("", -1, 0)
	gui.buttons[idBundled] = buttonText{"Bundled Java (recommended)", q.bundled}
	gui.buttons[idInstalled] = buttonText{"Installed Java", q.installed + "\n" + q.installedHome}
	procSetWindowTextW.Call(gui.bundled, uintptr(unsafe.Pointer(utf16("Bundled Java"))))
	procSetWindowTextW.Call(gui.installed, uintptr(unsafe.Pointer(utf16("Installed Java"))))
	showChoice(true)
	showWindow()
	procSetFocus.Call(gui.bundled)
}

func showChoice(show bool) {
	cmd := windows.SW_HIDE
	if show {
		cmd = windows.SW_SHOW
	}
	procShowWindow.Call(gui.bundled, uintptr(cmd))
	procShowWindow.Call(gui.installed, uintptr(cmd))
}

// showWindow brings the window back from the tray or the taskbar, in front.
func showWindow() {
	procShowWindow.Call(gui.hwnd, windows.SW_SHOW)
	if iconic, _, _ := procIsIconic.Call(gui.hwnd); iconic != 0 {
		procShowWindow.Call(gui.hwnd, windows.SW_RESTORE)
	}
	procSetForegroundWindow.Call(gui.hwnd)
}

// confirm asks a yes/no question, No by default.
func confirm(question string) bool {
	answer, _, _ := procMessageBoxW.Call(gui.hwnd, uintptr(unsafe.Pointer(utf16(question))),
		uintptr(unsafe.Pointer(utf16(appName))), 0x0004|0x0030|0x0100) // YESNO | ICONWARNING | DEFBUTTON2
	return answer == 6 // IDYES
}

// loadIcon loads the .exe's own icon (icon group 1, from go-winres) at size
// pixels (0: the small icon size), or Windows' default application icon.
func loadIcon(instance uintptr, size int) uintptr {
	if size == 0 {
		cx, _, _ := procGetSystemMetrics.Call(49) // SM_CXSMICON
		size = int(cx)
	}
	if icon, _, _ := procLoadImageW.Call(instance, 1, 1, uintptr(size), uintptr(size), 0); icon != 0 { // IMAGE_ICON
		return icon
	}
	icon, _, _ := procLoadIconW.Call(0, 32512) // IDI_APPLICATION
	return icon
}

func utf16(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p, _ = windows.UTF16PtrFromString("?")
	}
	return p
}

// Win32 structures.

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

type winMsg struct {
	HWnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

type paintStruct struct {
	HDC         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type measureItemStruct struct {
	CtlType, CtlID, ItemID, ItemWidth, ItemHeight uint32
	ItemData                                      uintptr
}

type drawItemStruct struct {
	CtlType, CtlID, ItemID, ItemAction, ItemState uint32
	HwndItem, HDC                                 uintptr
	RcItem                                        rect
	ItemData                                      uintptr
}

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")

	procAdjustWindowRectEx       = user32.NewProc("AdjustWindowRectEx")
	procAdjustWindowRectExForDpi = user32.NewProc("AdjustWindowRectExForDpi")
	procAppendMenuW              = user32.NewProc("AppendMenuW")
	procBeginPaint               = user32.NewProc("BeginPaint")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procDrawIconEx               = user32.NewProc("DrawIconEx")
	procDrawTextW                = user32.NewProc("DrawTextW")
	procEndPaint                 = user32.NewProc("EndPaint")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procFillRect                 = user32.NewProc("FillRect")
	procGetClientRect            = user32.NewProc("GetClientRect")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procGetDC                    = user32.NewProc("GetDC")
	procGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procGetSysColorBrush         = user32.NewProc("GetSysColorBrush")
	procGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	procGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procInvalidateRect           = user32.NewProc("InvalidateRect")
	procIsDialogMessageW         = user32.NewProc("IsDialogMessageW")
	procIsIconic                 = user32.NewProc("IsIconic")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procLoadCursorW              = user32.NewProc("LoadCursorW")
	procLoadIconW                = user32.NewProc("LoadIconW")
	procLoadImageW               = user32.NewProc("LoadImageW")
	procMessageBoxW              = user32.NewProc("MessageBoxW")
	procMoveWindow               = user32.NewProc("MoveWindow")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	procReleaseDC                = user32.NewProc("ReleaseDC")
	procSendMessageW             = user32.NewProc("SendMessageW")
	procSetFocus                 = user32.NewProc("SetFocus")
	procSetTimer                 = user32.NewProc("SetTimer")
	procKillTimer                = user32.NewProc("KillTimer")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procSetMenuDefaultItem       = user32.NewProc("SetMenuDefaultItem")
	procSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procSetWindowTextW           = user32.NewProc("SetWindowTextW")
	procShowWindow               = user32.NewProc("ShowWindow")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procUpdateWindow             = user32.NewProc("UpdateWindow")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procIsProcessInJob   = kernel32.NewProc("IsProcessInJob")

	procCreateFontW      = gdi32.NewProc("CreateFontW")
	procCreatePen        = gdi32.NewProc("CreatePen")
	procRoundRect        = gdi32.NewProc("RoundRect")
	procSetBkColor       = gdi32.NewProc("SetBkColor")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procSelectObject     = gdi32.NewProc("SelectObject")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procSetTextColor     = gdi32.NewProc("SetTextColor")

	procInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	procDwmSetWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	procSetWindowTheme        = windows.NewLazySystemDLL("uxtheme.dll").NewProc("SetWindowTheme")
)
