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

// runSession follows the session:
//  1. "starting" until Bolt's window is on screen;
//  2. "waiting" until the game (RuneLite or the official client) has a
//     window, then the launcher's window hides in the tray (by the clock);
//  3. it waits until every process in the job has exited.
//
// exited receives the result of bolt.exe's cmd.Wait.
func runSession(boltDir string, job windows.Handle, exited <-chan error) error {
	start := time.Now()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	boltSeen, gameSeen := false, false
	section("Playing")

	for {
		if !gameSeen {
			bolt, game := scanWindows(boltDir, job)
			if (bolt || game) && !boltSeen {
				boltSeen = true
				ok("Bolt", "open: choose your account and press Play")
			}
			if game {
				gameSeen = true
				ok("Game", "running")
				note("Tray", "this window waits in the tray, by the clock")
				more("Closing it closes Bolt, RuneLite and the game.")
				ui.status("Playing", -1, 0)
				toTray()
			}
		}
		switch {
		case !boltSeen:
			activity("Starting Bolt...  %ds", int(time.Since(start).Seconds()))
		case !gameSeen:
			activity("Waiting for you to press Play in Bolt...")
		}

		// Everything Bolt started has exited: only this process is left.
		if n, err := jobProcesses(job); err == nil && n <= 1 {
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
