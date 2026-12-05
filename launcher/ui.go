package main

import (
	"fmt"
	"strings"
)

// Console styling. Only characters found in the classic Windows console fonts
// (Consolas, Lucida Console) are used, so nothing shows as empty boxes. Colours
// are ANSI escape codes, used only once the console accepts them (colorOn).

var colorOn bool

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[90m"
	ansiRed    = "\x1b[91m"
	ansiGreen  = "\x1b[92m"
	ansiYellow = "\x1b[93m"
	ansiCyan   = "\x1b[96m"
)

const (
	uiWidth    = 64 // width of the header box and section rules
	labelWidth = 9  // status labels: "Folder", "RuneLite", ...
)

// detailIndent lines continuation text up with the detail column of status().
var detailIndent = strings.Repeat(" ", 3+1+2+labelWidth+2)

func paint(code, s string) string {
	if !colorOn || s == "" {
		return s
	}
	return code + s + ansiReset
}

// say prints raw text to the console.
func say(format string, a ...any) { fmt.Printf(format, a...) }

// header prints the boxed title.
func header() {
	inner := uiWidth - 4
	line := strings.Repeat("═", inner+2)
	row := func(text, code string) {
		pad := inner - len([]rune(text))
		say("  %s %s%s %s\n", paint(ansiCyan, "║"), paint(code, text), strings.Repeat(" ", pad), paint(ansiCyan, "║"))
	}
	say("\n  %s\n", paint(ansiCyan, "╔"+line+"╗"))
	row(appName+" "+version, ansiBold)
	row("portable launcher for Bolt and RuneLite", ansiDim)
	say("  %s\n", paint(ansiCyan, "╚"+line+"╝"))
}

// section prints a heading rule: "  ── Title ───────".
func section(title string) {
	rest := uiWidth - 4 - len([]rune(title))
	if rest < 3 {
		rest = 3
	}
	say("\n  %s %s %s\n", paint(ansiDim, "──"), paint(ansiBold, title), paint(ansiDim, strings.Repeat("─", rest)))
}

// Status lines: a coloured mark, a label, and the detail.
//
//	√  Bolt       ready
func ok(label, format string, a ...any)   { status(paint(ansiGreen, "√"), label, format, a...) }
func note(label, format string, a ...any) { status(paint(ansiYellow, "•"), label, format, a...) }
func busy(label, format string, a ...any) { status(paint(ansiCyan, "↓"), label, format, a...) }

func status(mark, label, format string, a ...any) {
	say("\r   %s  %s  %s%s\n", mark, paint(ansiBold, padRight(label, labelWidth)), fmt.Sprintf(format, a...), clearEOL())
}

// more prints a continuation line under the detail column, dimmed.
func more(format string, a ...any) {
	say("%s%s\n", detailIndent, paint(ansiDim, fmt.Sprintf(format, a...)))
}

// fail prints an error, indented, with every line of the message kept.
func fail(err error) {
	say("\n\n   %s  %s\n\n", paint(ansiRed, "×"), paint(ansiRed+ansiBold, "Something went wrong"))
	for _, line := range strings.Split(err.Error(), "\n") {
		say("      %s\n", line)
	}
}

// bar draws a progress bar for pct (0-100): [██████░░░░░░].
func bar(pct int64) string {
	const width = 24
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	full := int(pct * width / 100)
	return paint(ansiCyan, strings.Repeat("█", full)) + paint(ansiDim, strings.Repeat("░", width-full))
}

// clearEOL clears the rest of the line, so a shorter line fully replaces a
// longer one written with \r. Without escape codes, spaces do the same.
func clearEOL() string {
	if colorOn {
		return "\x1b[K"
	}
	return "        "
}

// clearLine wipes the current line (a progress bar or spinner) and returns
// the cursor to its start.
func clearLine() string {
	if colorOn {
		return "\r\x1b[2K"
	}
	return "\r" + strings.Repeat(" ", 78) + "\r"
}

func padRight(s string, n int) string {
	if pad := n - len([]rune(s)); pad > 0 {
		return s + strings.Repeat(" ", pad)
	}
	return s
}
