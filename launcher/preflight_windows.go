//go:build windows

package main

import (
	"os"
	"os/exec"

	"golang.org/x/sys/windows"
)

// preflight checks the launcher's folder before anything is written: not a
// temporary folder, not directly in a well-known folder such as Downloads,
// not somewhere that needs administrator rights, and writable.
func preflight(dir string) error {
	if err := checkLocation(dir, windowsFolders()); err != nil {
		return err
	}
	return checkWritable(dir)
}

func windowsFolders() folders {
	known := func(id *windows.KNOWNFOLDERID, name string) namedDir {
		p, _ := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
		return namedDir{p, name} // "" if this PC does not have it
	}
	f := folders{
		temp: os.TempDir(),
		common: []namedDir{
			known(windows.FOLDERID_Desktop, "Desktop"),
			known(windows.FOLDERID_Downloads, "Downloads"),
			known(windows.FOLDERID_Documents, "Documents"),
			known(windows.FOLDERID_Pictures, "Pictures"),
			known(windows.FOLDERID_Music, "Music"),
			known(windows.FOLDERID_Videos, "Videos"),
			known(windows.FOLDERID_Profile, "user"),
			known(windows.FOLDERID_PublicDesktop, "Public Desktop"),
			known(windows.FOLDERID_PublicDownloads, "Public Downloads"),
			known(windows.FOLDERID_PublicDocuments, "Public Documents"),
		},
		privileged: []namedDir{
			known(windows.FOLDERID_ProgramFiles, "Program Files"),
			known(windows.FOLDERID_ProgramFilesX86, "Program Files (x86)"),
			known(windows.FOLDERID_Windows, "the Windows folder"),
		},
	}
	if od := os.Getenv("OneDrive"); od != "" {
		f.common = append(f.common, namedDir{od, "OneDrive"})
	}
	return f
}

// hostJava returns the home folder of a Java 17+ already installed on this
// PC, or "".
func hostJava() string {
	pathJava, _ := exec.LookPath("java.exe")
	return findHostJava(os.Getenv("JAVA_HOME"), pathJava)
}
