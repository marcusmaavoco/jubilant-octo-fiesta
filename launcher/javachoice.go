package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// settings are the launcher's own choices, kept in .appdata.
type settings struct {
	Java string `json:"java,omitempty"` // javaBundled or javaInstalled
}

const (
	javaBundled   = "bundled"
	javaInstalled = "installed"
)

func settingsPath(l layout) string {
	return filepath.Join(l.appDir, appName+".json")
}

// loadSettings returns the saved settings, or empty ones if there are none
// or they cannot be read.
func loadSettings(l layout) settings {
	var s settings
	if b, err := os.ReadFile(settingsPath(l)); err == nil {
		json.Unmarshal(b, &s) //nolint:errcheck // unreadable: start over
	}
	return s
}

func saveSettings(l layout, s settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath(l), b, 0o644)
}

// chooseJava decides between the bundled Java and one installed on the PC
// (hostHome, "" if none). The first time an installed Java is found, ask
// asks the user and the answer is saved, so later starts do not ask again.
func chooseJava(l layout, hostHome string, ask func(bundled, installed, installedHome string) bool) (useInstalled bool, err error) {
	s := loadSettings(l)
	switch {
	case hostHome == "":
		if s.Java == javaInstalled {
			note("Java", "the installed Java chosen earlier is gone: using the bundled one")
		}
		return false, nil
	case s.Java == javaInstalled:
		return true, nil
	case s.Java == javaBundled:
		return false, nil
	}

	useInstalled = ask(bundledJavaDescription(l), describeJava(hostHome), hostHome)
	s.Java = javaBundled
	if useInstalled {
		s.Java = javaInstalled
	}
	if err := saveSettings(l, s); err != nil {
		return useInstalled, fmt.Errorf("could not save the Java choice:\n%w", err)
	}
	return useInstalled, nil
}

// bundledJavaDescription describes the Java runtime carried in the .exe,
// from its release file.
func bundledJavaDescription(l layout) string {
	if len(jreZip) > 0 {
		if zr, err := zip.NewReader(bytes.NewReader(jreZip), int64(len(jreZip))); err == nil {
			for _, f := range zr.File {
				if strings.TrimPrefix(f.Name, "./") == "release" {
					if r, err := f.Open(); err == nil {
						data, _ := io.ReadAll(r)
						r.Close()
						return describeRelease(data)
					}
				}
			}
		}
	}
	return describeJava(l.jre)
}

// describeJava describes the Java runtime in home, from its release file.
func describeJava(home string) string {
	data, _ := os.ReadFile(filepath.Join(home, "release"))
	return describeRelease(data)
}

// describeRelease turns a Java release file into "Java 17.0.12, Oracle
// Corporation, GraalVM 23.0.5".
func describeRelease(data []byte) string {
	rel := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			rel[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	if rel["JAVA_VERSION"] == "" {
		return "Java (version unknown)"
	}
	d := "Java " + rel["JAVA_VERSION"]
	if v := rel["IMPLEMENTOR"]; v != "" {
		d += ", " + v
	}
	if v := rel["GRAALVM_VERSION"]; v != "" {
		d += ", GraalVM " + v
	}
	return d
}
