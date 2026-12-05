package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// What the launcher shows the user goes through ui. On Windows that is the
// launcher's window (gui_windows.go); tests and other systems get plain text.

type lineKind int

const (
	lineSection lineKind = iota // a heading: "Checking location"
	lineOK                      // √  label  detail
	lineNote                    // •  label  detail: worth knowing, not a problem
	lineAsk                     // ?  a question, answered with buttons
	lineMore                    // continuation under the detail, dimmed
	lineError                   // part of an error: label is the heading, text a line of it
)

type uiLine struct {
	kind  lineKind
	label string
	text  string
}

type view interface {
	// line adds a line to the log.
	line(uiLine)
	// status shows what is going on now, under the log. done < 0: no
	// progress bar; total <= 0: a bar that only shows activity; otherwise a
	// bar at done of total. Empty text and done < 0 clear it.
	status(text string, done, total int64)
	// askJava asks whether to use the Java installed on the PC (true) or the
	// bundled one (false).
	askJava(bundled, installed, installedHome string) bool
}

var ui view = textView{os.Stdout}

func section(title string) { ui.line(uiLine{kind: lineSection, text: title}) }

func ok(label, format string, a ...any) {
	ui.line(uiLine{kind: lineOK, label: label, text: fmt.Sprintf(format, a...)})
}

func note(label, format string, a ...any) {
	ui.line(uiLine{kind: lineNote, label: label, text: fmt.Sprintf(format, a...)})
}

func more(format string, a ...any) { ui.line(uiLine{kind: lineMore, text: fmt.Sprintf(format, a...)}) }

// activity shows a step in progress, with a bar that shows activity only.
func activity(format string, a ...any) { ui.status(fmt.Sprintf(format, a...), 0, 0) }

// fail shows an error, with every line of the message kept.
func fail(err error) {
	ui.status("", -1, 0)
	ui.line(uiLine{kind: lineError, label: "Something went wrong"})
	for _, line := range strings.Split(err.Error(), "\n") {
		ui.line(uiLine{kind: lineError, text: line})
	}
}

// textView writes the log as plain text and never asks: the bundled Java.
type textView struct{ w io.Writer }

func (v textView) line(l uiLine) {
	switch l.kind {
	case lineSection:
		fmt.Fprintf(v.w, "\n== %s\n", l.text)
	case lineMore:
		fmt.Fprintf(v.w, "             %s\n", l.text)
	case lineError:
		if l.label != "" {
			fmt.Fprintf(v.w, "\nx  %s\n", l.label)
		} else {
			fmt.Fprintf(v.w, "   %s\n", l.text)
		}
	default:
		fmt.Fprintf(v.w, "   %-9s %s\n", l.label, l.text)
	}
}

func (textView) status(string, int64, int64) {}

func (textView) askJava(string, string, string) bool { return false }
