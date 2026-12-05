package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testFolders() folders {
	return folders{
		temp: `C:\Users\me\AppData\Local\Temp`,
		common: []namedDir{
			{`C:\Users\me\Desktop`, "Desktop"},
			{`C:\Users\me\Downloads`, "Downloads"},
			{`C:\Users\me`, "user"},
		},
		privileged: []namedDir{
			{`C:\Program Files`, "Program Files"},
			{`C:\Windows`, "the Windows folder"},
		},
	}
}

func TestCheckLocation(t *testing.T) {
	for _, tc := range []struct {
		dir     string
		wantErr string // "" for allowed
	}{
		{`C:\Games\jof`, ""},
		{`C:\Users\me\Downloads\jof`, ""},
		{`c:\users\me\desktop\Bolt\`, ""},
		{`D:\Portable\jof`, ""},
		{`C:\Program Files Extra\jof`, ""}, // only a name prefix, not inside
		{`C:\Users\me\Downloads`, "Downloads folder"},
		{`c:/users/ME/desktop/`, "Desktop folder"},
		{`C:\Users\me`, "user folder"},
		{`D:\`, "root of drive D:"},
		{`E:`, "root of drive E:"},
		{`C:\Program Files\jof`, "administrator rights"},
		{`C:\Program Files`, "administrator rights"},
		{`C:\Windows\System32`, "administrator rights"},
		{`C:\Users\me\AppData\Local\Temp\Temp1_jof.zip`, "zip file"},
	} {
		err := checkLocation(tc.dir, testFolders())
		switch {
		case tc.wantErr == "" && err != nil:
			t.Errorf("%s: unexpected error: %v", tc.dir, err)
		case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
			t.Errorf("%s: got %v, want error containing %q", tc.dir, err, tc.wantErr)
		}
	}
}

func TestCheckWritable(t *testing.T) {
	dir := t.TempDir()
	if err := checkWritable(dir); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Error("write test left a file behind")
	}
	if err := checkWritable(filepath.Join(dir, "missing")); err == nil {
		t.Error("unwritable folder passed")
	}
}

func fakeJava(t *testing.T, version string) string {
	t.Helper()
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "bin"), 0o755)
	for _, exe := range []string{"java.exe", "javaw.exe"} {
		os.WriteFile(filepath.Join(home, "bin", exe), nil, 0o755)
	}
	if version != "" {
		os.WriteFile(filepath.Join(home, "release"),
			[]byte("IMPLEMENTOR=\"x\"\nJAVA_VERSION=\""+version+"\"\n"), 0o644)
	}
	return home
}

func TestFindHostJava(t *testing.T) {
	j21 := fakeJava(t, "21.0.5")
	j17 := fakeJava(t, "17.0.2")
	j8 := fakeJava(t, "1.8.0_392")
	noRelease := fakeJava(t, "")

	for _, tc := range []struct {
		name, javaHome, pathJava, want string
	}{
		{"JAVA_HOME 21", j21, "", j21},
		{"JAVA_HOME wins over PATH", j17, filepath.Join(j21, "bin", "java.exe"), j17},
		{"old JAVA_HOME, PATH 17", j8, filepath.Join(j17, "bin", "java.exe"), j17},
		{"only Java 8", j8, filepath.Join(j8, "bin", "java.exe"), ""},
		{"no release file", noRelease, "", ""},
		{"nothing", "", "", ""},
		{"JAVA_HOME missing", filepath.Join(j21, "nope"), "", ""},
	} {
		if got := findHostJava(tc.javaHome, tc.pathJava); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
