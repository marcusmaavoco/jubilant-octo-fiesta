//go:build windows

// Command jubilant-octo-fiesta is a portable, single-file launcher for Bolt.
//
// On each start it:
//  1. checks its folder: not a temporary folder (opened from a zip), not
//     directly in Desktop, Downloads or a similar folder, not somewhere that
//     needs administrator rights, and writable;
//  2. if a Java 17+ is installed on the PC, asks once whether to use it or
//     the bundled one (the answer is saved in .appdata); the bundled Java is
//     unpacked into .appdata\jre (first run, or when it changes);
//  3. downloads the official Bolt Windows build into .appdata\bolt if it is
//     missing, and the RuneLite launcher into .appdata\runelite;
//  4. writes Bolt's default settings if Bolt has none yet (Bolt only saves
//     them once a setting is changed): close after launch, and RuneLite from
//     .appdata\runelite as the custom JAR. Existing settings are left alone;
//  5. starts Bolt with APPDATA, LOCALAPPDATA and Java's user.home pointed at
//     .appdata and JAVA_HOME at the chosen Java, so nothing is saved outside
//     the launcher's folder.
//
// It shows what it does in a small window, which stays open while Bolt runs
// and hides in the tray (by the clock) once the game is on screen: click the
// tray icon to open it again. Bolt and everything it starts (RuneLite, the
// game) are tied to it: closing the window (or Quit in the tray icon's menu)
// closes them all, after asking, and the window closes by itself once they
// have all exited. See gui_windows.go.
//
// .appdata is marked hidden, so only the .exe shows in the folder.
// Bolt itself is not modified.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func main() {
	// 1. The window first, before anything else.
	if err := openWindow(); err != nil {
		messageBox("Could not open the launcher's window:\n" + err.Error())
		os.Exit(1)
	}
	ui = guiView{}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				fail(fmt.Errorf("internal error: %v", r))
				finish(true)
			}
		}()
		err := run()
		if err != nil {
			fail(err)
		}
		finish(err != nil)
	}()
	messageLoop()
}

func run() error {
	// 2. Location and path checks, before anything is written.
	section("Checking location")
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not find the launcher's own folder: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	l := newLayout(filepath.Dir(exe))

	if err := preflight(l.root); err != nil {
		return err
	}
	ok("Folder", "%s", l.root)
	more("a folder of its own, and writable")

	host := hostJava()
	if host != "" {
		note("Java", "installed on this PC: %s", describeJava(host))
		more("%s", host)
	} else {
		ok("Java", "none installed: the bundled Java will be used")
	}

	// 3. Everything else.
	section("Preparing")
	if err := os.MkdirAll(l.appDir, 0o755); err != nil {
		return fmt.Errorf("could not create %s\n(is the folder writable?)\n%w", l.appDir, err)
	}
	hide(l.appDir)

	useInstalled, err := chooseJava(l, host, ui.askJava)
	if err != nil {
		return err
	}
	javaHome := host
	if useInstalled {
		ok("Java", "installed: %s", describeJava(host))
	} else {
		ok("Java", "bundled: %s", bundledJavaDescription(l))
		if err := ensureJRE(l); err != nil {
			return err
		}
		javaHome = l.jre
	}
	if err := ensureBolt(l); err != nil {
		return err
	}
	if err := ensureRuneLite(l); err != nil {
		return err
	}
	created, err := createBoltConfig(l)
	if err != nil {
		return fmt.Errorf("could not write Bolt's default settings:\n%w", err)
	}
	if created {
		ok("Settings", "wrote Bolt's default settings")
	} else {
		ok("Settings", "keeping Bolt's saved settings")
	}

	// Join a kill-on-close job before starting Bolt: Bolt and everything it
	// starts join it too, and all of them end when this process does.
	job, err := newSessionJob()
	if err != nil {
		return fmt.Errorf("could not tie Bolt to the launcher:\n%w", err)
	}

	cmd := exec.Command(l.boltExe)
	cmd.Dir = l.boltDir
	cmd.Env = boltEnv(l, javaHome, os.Environ())
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start Bolt:\n%w", err)
	}
	boltStarted.Store(true)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	return runSession(l.boltDir, job, exited)
}

// hide sets the hidden attribute on path, if it is not set already. Failing
// to hide the folder is not worth stopping the launch for.
func hide(path string) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil || attrs&windows.FILE_ATTRIBUTE_HIDDEN != 0 {
		return
	}
	windows.SetFileAttributes(p, attrs|windows.FILE_ATTRIBUTE_HIDDEN) //nolint:errcheck
}
