package main

import (
	"path/filepath"
	"strings"
)

// layout holds the launcher's folders. Everything goes in one hidden folder,
// .appdata, next to the .exe. It also stands in for %APPDATA%,
// %LOCALAPPDATA% and Java's user.home, so Bolt's bolt-launcher folder,
// RuneLite's .runelite folder and the game cache are kept in it too.
type layout struct {
	root        string // folder containing the launcher
	appDir      string // .appdata\: everything below lives in here
	boltDir     string // bolt\: official Bolt Windows build
	boltExe     string
	jre         string // jre\: bundled Java runtime
	javaw       string
	runeliteDir string // runelite\: RuneLite launcher, used by Bolt as its custom JAR
	runeliteJar string
}

func newLayout(root string) layout {
	l := layout{root: root}
	l.appDir = filepath.Join(root, ".appdata")
	l.boltDir = filepath.Join(l.appDir, "bolt")
	l.boltExe = filepath.Join(l.boltDir, "bolt.exe")
	l.jre = filepath.Join(l.appDir, "jre")
	l.javaw = filepath.Join(l.jre, "bin", "javaw.exe")
	l.runeliteDir = filepath.Join(l.appDir, "runelite")
	l.runeliteJar = filepath.Join(l.runeliteDir, "RuneLite.jar")
	return l
}

// boltEnv returns the environment Bolt is started with: base (the launcher's
// own environment) with the per-user folders pointed at .appdata and Java at
// javaHome (the bundled runtime, or one already installed on the PC). Bolt
// reads its data folder from APPDATA, so its settings and data end up in
// .appdata\bolt-launcher.
func boltEnv(l layout, javaHome string, base []string) []string {
	set := map[string]string{
		"APPDATA":      l.appDir,
		"LOCALAPPDATA": l.appDir,
		// Java started by Bolt (RuneLite) uses javaHome...
		"JAVA_HOME": javaHome,
		// ...and keeps .runelite and the game cache in .appdata.
		"JAVA_TOOL_OPTIONS": `"-Duser.home=` + l.appDir + `"`,
	}
	drop := map[string]bool{"_JAVA_OPTIONS": true} // would override JAVA_TOOL_OPTIONS
	path := filepath.Join(javaHome, "bin")

	env := make([]string, 0, len(base)+len(set)+1)
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		if k == "" {
			// Windows keeps per-drive working directories as "=C:=C:\..." entries.
			env = append(env, kv)
			continue
		}
		key := strings.ToUpper(k) // Windows variable names ignore case
		switch {
		case key == "PATH":
			if v != "" {
				path += ";" + v
			}
		case drop[key]:
		default:
			if _, ok := set[key]; !ok {
				env = append(env, kv)
			}
		}
	}
	for k, v := range set {
		env = append(env, k+"="+v)
	}
	return append(env, "PATH="+path)
}
