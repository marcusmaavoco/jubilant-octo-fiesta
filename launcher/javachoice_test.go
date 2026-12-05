package main

import (
	"os"
	"testing"
)

// asker answers like the user would, and counts the questions.
type asker struct {
	answer bool
	asked  int
}

func (a *asker) ask(bundled, installed, installedHome string) bool {
	a.asked++
	return a.answer
}

func TestChooseJavaAsksOnce(t *testing.T) {
	l := newLayout(t.TempDir())
	os.MkdirAll(l.appDir, 0o755)
	host := fakeJava(t, "21.0.5")

	// First start with an installed Java: asks, user picks it.
	a := &asker{answer: true}
	use, err := chooseJava(l, host, a.ask)
	if err != nil || !use || a.asked != 1 {
		t.Fatalf("first start: got %v, %v, asked %d times", use, err, a.asked)
	}

	// Later start: no question, same answer, whatever the user would say.
	a = &asker{answer: false}
	use, _ = chooseJava(l, host, a.ask)
	if !use || a.asked != 0 {
		t.Errorf("second start asked again or changed: %v, asked %d times", use, a.asked)
	}

	// Installed Java removed: bundled, with a note.
	use, _ = chooseJava(l, "", a.ask)
	if use || a.asked != 0 {
		t.Error("missing installed Java still chosen, or asked")
	}
}

func TestChooseJavaNoInstalledJavaDoesNotAsk(t *testing.T) {
	l := newLayout(t.TempDir())
	os.MkdirAll(l.appDir, 0o755)
	a := &asker{answer: true}
	use, err := chooseJava(l, "", a.ask)
	if err != nil || use || a.asked != 0 {
		t.Errorf("got %v, %v, asked %d times", use, err, a.asked)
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
