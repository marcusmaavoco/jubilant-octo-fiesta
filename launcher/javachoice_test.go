package main

import (
	"bufio"
	"io"
	"os"
	"strings"
	"testing"
)

func TestAskJava(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  bool
	}{
		{"\n", false},
		{"1\n", false},
		{"2\n", true},
		{" 2 \r\n", true},
		{"x\n3\n2\n", true}, // asks again until 1 or 2
		{"", false},         // no input at all: bundled
		{"2", true},         // no newline before end of input
	} {
		var out strings.Builder
		got := askJava(bufio.NewReader(strings.NewReader(tc.input)), &out, "B", "I", `C:\Java`)
		if got != tc.want {
			t.Errorf("input %q: got %v, want %v\n%s", tc.input, got, tc.want, out.String())
		}
	}
}

func TestChooseJavaAsksOnce(t *testing.T) {
	l := newLayout(t.TempDir())
	os.MkdirAll(l.appDir, 0o755)
	host := fakeJava(t, "21.0.5")

	// First start with an installed Java: asks, user picks it.
	var out strings.Builder
	use, err := chooseJava(l, host, bufio.NewReader(strings.NewReader("2\n")), &out)
	if err != nil || !use {
		t.Fatalf("first start: got %v, %v", use, err)
	}
	if !strings.Contains(out.String(), "Choose 1 or 2") {
		t.Error("did not ask")
	}

	// Later start: no question, same answer. Input would say bundled.
	out.Reset()
	use, _ = chooseJava(l, host, bufio.NewReader(strings.NewReader("1\n")), &out)
	if !use || strings.Contains(out.String(), "Choose") {
		t.Errorf("second start asked again or changed: %v\n%s", use, out.String())
	}

	// Installed Java removed: bundled, with a note.
	out.Reset()
	use, _ = chooseJava(l, "", bufio.NewReader(strings.NewReader("")), io.Discard)
	if use {
		t.Error("missing installed Java still chosen")
	}
}

func TestChooseJavaNoInstalledJavaDoesNotAsk(t *testing.T) {
	l := newLayout(t.TempDir())
	os.MkdirAll(l.appDir, 0o755)
	var out strings.Builder
	use, err := chooseJava(l, "", bufio.NewReader(strings.NewReader("2\n")), &out)
	if err != nil || use || out.Len() != 0 {
		t.Errorf("got %v, %v, output %q", use, err, out.String())
	}
	if _, err := os.Stat(settingsPath(l)); err == nil {
		t.Error("choice saved without asking: a Java installed later would never be offered")
	}
}

func TestDescribeRelease(t *testing.T) {
	got := describeRelease([]byte("IMPLEMENTOR=\"Oracle Corporation\"\r\nJAVA_VERSION=\"17.0.12\"\r\nGRAALVM_VERSION=\"23.0.5\"\r\n"))
	if want := "Java 17.0.12, Oracle Corporation, GraalVM 23.0.5"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := describeRelease(nil); got != "Java (version unknown)" {
		t.Errorf("empty: got %q", got)
	}
}
