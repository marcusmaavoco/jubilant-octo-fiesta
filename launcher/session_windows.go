//go:build windows

package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// newSessionJob puts this process in a new job object that kills every
// process in it when its last handle closes. Processes started afterwards
// (Bolt, its helpers, RuneLite, the game) join the job automatically. The
// handle is not inherited, so it closes when this process ends, however it
// ends: console closed, Ctrl+C, crash.
func newSessionJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// jobobjectBasicAccountingInformation is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION,
// which x/sys/windows does not define.
type jobobjectBasicAccountingInformation struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

// jobProcesses returns how many processes are running in the job, this one
// included.
func jobProcesses(job windows.Handle) (uint32, error) {
	var info jobobjectBasicAccountingInformation
	err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil)
	return info.ActiveProcesses, err
}

// runSession follows the session in the console:
//  1. a spinner until Bolt's window is on screen;
//  2. a spinner until the game (RuneLite or the official client) has a
//     window, then the console is minimized to the taskbar;
//  3. it stays open until every process in the job has exited.
//
// exited receives the result of bolt.exe's cmd.Wait.
func runSession(boltDir string, job windows.Handle, exited <-chan error) error {
	start := time.Now()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	spinner := `|/-\`
	boltSeen, gameSeen := false, false
	section("Playing")

	for i := 0; ; i++ {
		if !gameSeen {
			bolt, game := scanWindows(boltDir, job)
			if (bolt || game) && !boltSeen {
				boltSeen = true
				ok("Bolt", "open: choose your account and press Play")
			}
			if game {
				gameSeen = true
				ok("Game", "running")
				say("\n   %s  %s\n      %s\n\n",
					paint(ansiYellow, "!"),
					paint(ansiBold, "Keep this window open while you play."),
					"Closing it closes Bolt, RuneLite and the game. It waits in the taskbar.")
				minimizeConsole()
			}
		}
		switch {
		case !boltSeen:
			say("\r   %s  %s  starting... %s%s", paint(ansiCyan, string(spinner[i%len(spinner)])),
				paint(ansiBold, padRight("Bolt", labelWidth)), paint(ansiDim, fmt.Sprintf("%ds", int(time.Since(start).Seconds()))), clearEOL())
		case !gameSeen:
			say("\r   %s  %s  waiting for you to press Play...%s", paint(ansiCyan, string(spinner[i%len(spinner)])),
				paint(ansiBold, padRight("Game", labelWidth)), clearEOL())
		}

		// Everything Bolt started has exited: only this process is left.
		if n, err := jobProcesses(job); err == nil && n <= 1 {
			say("%s", clearLine())
			ok("Done", "Bolt, RuneLite and the game have closed")
			return nil
		}

		select {
		case err := <-exited:
			exited = nil // a nil channel is never ready again
			if err != nil && !boltSeen {
				return fmt.Errorf("Bolt closed before its window opened:\n%w", err)
			}
		case <-tick.C:
		}
	}
}

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procEnumWindows          = user32.NewProc("EnumWindows")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procShowWindow           = user32.NewProc("ShowWindow")
	procGetConsoleWindow     = kernel32.NewProc("GetConsoleWindow")
	procIsProcessInJob       = kernel32.NewProc("IsProcessInJob")
)

// minimizeConsole sends the launcher's console window to the taskbar.
func minimizeConsole() {
	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd != 0 {
		procShowWindow.Call(hwnd, windows.SW_MINIMIZE)
	}
}

type procKind int

const (
	otherProc procKind = iota
	boltProc           // .exe in the bolt folder: Bolt or one of its helpers
	gameProc           // anything else Bolt started: RuneLite, the official client
)

// State for enumWindowsProc. Windows only allows a limited number of Go
// callbacks per process, so the callback is created once and shares this.
var (
	enumBoltPrefix string
	enumJob        windows.Handle
	enumKinds      map[uint32]procKind
	enumBolt       bool
	enumGame       bool
	enumCallback   = syscall.NewCallback(enumWindowsProc)
)

// scanWindows reports whether a visible, titled top-level window belongs to
// Bolt (bolt) or to another process in the job (game).
func scanWindows(boltDir string, job windows.Handle) (bolt, game bool) {
	enumBoltPrefix = strings.ToLower(boltDir) + `\`
	enumJob = job
	enumKinds = map[uint32]procKind{}
	enumBolt, enumGame = false, false
	procEnumWindows.Call(enumCallback, 0)
	return enumBolt, enumGame
}

func enumWindowsProc(hwnd, _ uintptr) uintptr {
	if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
		return 1
	}
	if n, _, _ := procGetWindowTextLengthW.Call(hwnd); n == 0 {
		return 1
	}
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	kind, seen := enumKinds[pid]
	if !seen {
		kind = classify(pid)
		enumKinds[pid] = kind
	}
	switch kind {
	case boltProc:
		enumBolt = true
	case gameProc:
		enumGame = true
		return 0 // the game is what matters most: stop enumerating
	}
	return 1
}

// classify tells which part of the session a process is.
func classify(pid uint32) procKind {
	if pid == windows.GetCurrentProcessId() {
		return otherProc
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return otherProc
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err == nil &&
		strings.HasPrefix(strings.ToLower(windows.UTF16ToString(buf[:size])), enumBoltPrefix) {
		return boltProc
	}
	var inJob int32
	if ok, _, _ := procIsProcessInJob.Call(uintptr(h), uintptr(enumJob), uintptr(unsafe.Pointer(&inJob))); ok != 0 && inJob != 0 {
		return gameProc
	}
	return otherProc
}
