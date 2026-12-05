package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// namedDir is a well-known Windows folder, with the name used in messages.
type namedDir struct {
	path string
	name string
}

// folders holds the well-known folders checkLocation compares against.
type folders struct {
	temp       string     // %TEMP%: Explorer runs .exe files from inside a zip here
	common     []namedDir // Desktop, Downloads, ...: fine, but only in a subfolder
	privileged []namedDir // Program Files, Windows: need administrator rights
}

// checkLocation refuses folders the launcher should not run from: it keeps
// its files in .appdata next to itself, so it needs a folder of its own that
// it can write to.
func checkLocation(dir string, f folders) error {
	d := normPath(dir)
	move := "Move " + appName + ".exe into a folder of its own, for example\n  C:\\Games\\" + appName + "\\"

	if f.temp != "" && isUnder(d, normPath(f.temp)) {
		return fmt.Errorf("%s.exe is running from a temporary folder:\n  %s\n\n"+
			"This happens when it is opened straight from a zip file.\n"+
			"Extract it from the zip first, then run it from there.", appName, dir)
	}
	if isDriveRoot(d) {
		return fmt.Errorf("%s.exe is in the root of drive %s\n\n%s", appName, strings.ToUpper(d[:2]), move)
	}
	for _, c := range f.common {
		if c.path != "" && d == normPath(c.path) {
			return fmt.Errorf("%s.exe is directly in your %s folder:\n  %s\n\n"+
				"It keeps its files in a folder next to itself, so give it a folder of its own,\n"+
				"for example\n  %s\n", appName, c.name, dir, filepath.Join(c.path, appName))
		}
	}
	for _, p := range f.privileged {
		if p.path != "" && isUnder(d, normPath(p.path)) {
			return fmt.Errorf("%s.exe is inside %s, which needs administrator rights:\n  %s\n\n%s",
				appName, p.name, dir, move)
		}
	}
	return nil
}

// checkWritable creates and removes a file in dir, to catch folders that need
// administrator rights without being one of the well-known ones.
func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return fmt.Errorf("%s.exe cannot write to its folder:\n  %s\n\n%v\n\n"+
			"This folder may need administrator rights. Move %s.exe into a folder of\n"+
			"its own that you can write to, for example\n  C:\\Games\\%s\\",
			appName, dir, err, appName, appName)
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return nil
}

// normPath makes a Windows path comparable: lower case, backslashes, no
// trailing backslash except after a drive letter ("c:\").
func normPath(p string) string {
	p = strings.ToLower(strings.ReplaceAll(p, "/", `\`))
	for len(p) > 3 && strings.HasSuffix(p, `\`) {
		p = p[:len(p)-1]
	}
	if len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	return p
}

// isUnder reports whether normalised path p is dir or inside it.
func isUnder(p, dir string) bool {
	if p == dir {
		return true
	}
	if !strings.HasSuffix(dir, `\`) {
		dir += `\`
	}
	return strings.HasPrefix(p, dir)
}

func isDriveRoot(p string) bool {
	return len(p) == 3 && p[1] == ':' && p[2] == '\\'
}

// minJavaMajor is the oldest Java an installed runtime may be to be used
// instead of the bundled one, which is Java 17.
const minJavaMajor = 17

// findHostJava returns the home folder of a Java already installed on this
// PC, or "" if there is none recent enough. It looks at JAVA_HOME first, then
// at java.exe found on PATH (pathJava, "" if none).
func findHostJava(javaHome, pathJava string) string {
	if javaHome != "" && usableJava(javaHome) {
		return javaHome
	}
	if pathJava != "" {
		if resolved, err := filepath.EvalSymlinks(pathJava); err == nil {
			pathJava = resolved
		}
		home := filepath.Dir(filepath.Dir(pathJava)) // ...\bin\java.exe -> ...
		if usableJava(home) {
			return home
		}
	}
	return ""
}

// usableJava reports whether home holds a Java runtime of at least
// minJavaMajor, going by its bin folder and its release file.
func usableJava(home string) bool {
	for _, exe := range []string{"java.exe", "javaw.exe"} {
		if !isFile(filepath.Join(home, "bin", exe)) {
			return false
		}
	}
	return javaMajor(filepath.Join(home, "release")) >= minJavaMajor
}

// javaMajor reads JAVA_VERSION from a Java release file and returns its major
// version (8 for "1.8.0_392", 17 for "17.0.2"), or 0 if it cannot tell.
func javaMajor(releaseFile string) int {
	f, err := os.Open(releaseFile)
	if err != nil {
		return 0
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		v, ok := strings.CutPrefix(strings.TrimSpace(s.Text()), "JAVA_VERSION=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		v = strings.TrimPrefix(v, "1.") // 1.8.0 -> 8.0
		major, _, _ := strings.Cut(v, ".")
		major, _, _ = strings.Cut(major, "_")
		n, _ := strconv.Atoi(major)
		return n
	}
	return 0
}
