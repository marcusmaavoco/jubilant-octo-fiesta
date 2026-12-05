//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// The tray icon. Minimizing the window, or the game starting, hides the
// window in the notification area (by the clock) instead of the taskbar.
// Clicking the icon brings the window back; right-clicking it opens a menu:
// open the window, or quit, which asks first if Bolt is running, like
// closing the window.
//
// The icon belongs to the launcher's window, and all of this runs on the
// window's thread.

// notifyIconData is NOTIFYICONDATAW.
type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     uintptr
}

const (
	nimAdd    = 0
	nimModify = 1
	nimDelete = 2

	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04
	nifInfo    = 0x10

	niifUser = 0x04

	wmTrayCallback = 0x8000 + 1 // WM_APP + 1
	wmClose        = 0x0010
	wmNull         = 0x0000
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205

	cmdShow = 1
	cmdQuit = 2
)

var (
	trayData           notifyIconData
	trayAdded          bool
	trayTold           bool    // the "still running" notification was shown
	trayTaskbarCreated uintptr // sent to every window when Explorer restarts
)

// hideToTray hides the window and shows the tray icon. The first time, a
// notification says where the window went. Without a tray (Explorer not
// running) the window just stays minimized in the taskbar.
func hideToTray() {
	if !addTray() {
		return
	}
	procShowWindow.Call(gui.hwnd, windows.SW_HIDE)
	if !trayTold {
		trayTold = true
		d := trayData
		d.UFlags = nifInfo
		d.DwInfoFlags = niifUser
		copyUTF16(d.SzInfoTitle[:], "Still running")
		copyUTF16(d.SzInfo[:], appName+" is in the tray. Click its icon to open the window.")
		procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d)))
	}
}

// addTray puts the icon in the tray, if it is not there yet, and reports
// whether it is there.
func addTray() bool {
	if trayAdded {
		return true
	}
	trayData = notifyIconData{
		HWnd:             gui.hwnd,
		UID:              1,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: wmTrayCallback,
		HIcon:            gui.smallIcon,
	}
	trayData.CbSize = uint32(unsafe.Sizeof(trayData))
	copyUTF16(trayData.SzTip[:], appName+"\nClick to open the window")
	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&trayData)))
	trayAdded = r != 0
	return trayAdded
}

// trayReAdd puts the icon back after Explorer restarted, which empties the
// tray.
func trayReAdd() {
	if trayAdded {
		procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&trayData)))
	}
}

// removeTray takes the icon away. Without this it lingers in the tray after
// the program ends, until the mouse passes over it.
func removeTray() {
	if trayAdded {
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&trayData)))
		trayAdded = false
	}
}

// trayEvent handles a mouse event on the icon: lParam is the mouse message.
func trayEvent(hwnd, lParam uintptr) {
	switch lParam & 0xffff {
	case wmLButtonUp:
		showWindow()
	case wmRButtonUp:
		trayMenu(hwnd)
	}
}

// trayMenu shows the right-click menu at the mouse pointer.
func trayMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	appendMenu(menu, 0, cmdShow, "Open window") // MF_STRING
	appendMenu(menu, 0x0800, 0, "")             // MF_SEPARATOR
	appendMenu(menu, 0, cmdQuit, "Quit")
	procSetMenuDefaultItem.Call(menu, cmdShow, 0)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Without the window in front the menu does not close when clicking
	// elsewhere; the WM_NULL after it is part of the same documented fix.
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, 0x0002|0x0020|0x0080|0x0100, // RIGHTBUTTON | BOTTOMALIGN | NONOTIFY | RETURNCMD
		uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdShow:
		showWindow()
	case cmdQuit:
		procPostMessageW.Call(hwnd, wmClose, 0, 0) // asks first if Bolt is running
	}
}

func appendMenu(menu uintptr, flags, id uintptr, text string) {
	var p *uint16
	if text != "" {
		p = utf16(text)
	}
	procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
}

// copyUTF16 copies s into a fixed-size, NUL-terminated buffer, cutting it
// short if it does not fit.
func copyUTF16(dst []uint16, s string) {
	u := windows.StringToUTF16(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
}
