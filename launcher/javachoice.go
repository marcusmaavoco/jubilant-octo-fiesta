package main

import (
	"archive/zip"
	"bufio"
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
// (hostHome, "" if none). The first time an installed Java is found, the user
// is asked and the answer is saved, so later starts do not ask again.
func chooseJava(l layout, hostHome string, in *bufio.Reader, out io.Writer) (useInstalled bool, err error) {
	s := loadSettings(l)
	switch {
	case hostHome == "":
		if s.Java == javaInstalled {
			fmt.Fprintf(out, "   %s  %s  the installed Java chosen earlier is gone: using the bundled one\n",
				paint(ansiYellow, "•"), paint(ansiBold, padRight("Java", labelWidth)))
		}
		return false, nil
	case s.Java == javaInstalled:
		return true, nil
	case s.Java == javaBundled:
		return false, nil
	}

	useInstalled = askJava(in, out, bundledJavaDescription(l), describeJava(hostHome), hostHome)
	s.Java = javaBundled
	if useInstalled {
		s.Java = javaInstalled
	}
	if err := saveSettings(l, s); err != nil {
		return useInstalled, fmt.Errorf("could not save the Java choice:\n%w", err)
	}
	return useInstalled, nil
}

// askJava asks in the console which Java to use. Enter, or no answer at all,
// means the bundled one.
func askJava(in *bufio.Reader, out io.Writer, bundled, installed, installedHome string) bool {
	fmt.Fprintf(out, "\n   %s  Java is already installed on this PC. Which one should be used?\n\n"+
		"        %s  Bundled     %s  %s\n"+
		"        %s  Installed   %s\n"+
		"                       %s\n\n"+
		"      %s\n\n"+
		"   %s  Choose 1 or 2 [1]: ",
		paint(ansiYellow, "?"),
		paint(ansiCyan+ansiBold, "1"), bundled, paint(ansiGreen, "(recommended)"),
		paint(ansiCyan+ansiBold, "2"), installed,
		paint(ansiDim, installedHome),
		paint(ansiDim, "Asked only once. To be asked again, delete .appdata\\"+appName+".json"),
		paint(ansiCyan, "»"))
	for {
		line, err := in.ReadString('\n')
		answer := strings.TrimSpace(line)
		if answer == "2" {
			fmt.Fprint(out, "\n")
			return true
		}
		if answer == "" || answer == "1" || err != nil {
			fmt.Fprint(out, "\n")
			return false
		}
		fmt.Fprintf(out, "   %s  Please type 1 or 2: ", paint(ansiCyan, "»"))
	}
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
