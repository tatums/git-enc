package cmd

import (
	"os"
)

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiRed    = "\033[31m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
	ansiCyan   = "\033[36m"
)

var colorEnabled bool

func init() {
	colorEnabled = isColorTerminal(os.Stdout)
}

func isColorTerminal(f *os.File) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func colorize(code, s string) string {
	if !colorEnabled {
		return s
	}
	return code + s + ansiReset
}

func cGreen(s string) string  { return colorize(ansiGreen, s) }
func cYellow(s string) string { return colorize(ansiYellow, s) }
func cRed(s string) string    { return colorize(ansiRed, s) }
func cCyan(s string) string   { return colorize(ansiCyan, s) }
func cBold(s string) string   { return colorize(ansiBold, s) }
func cDim(s string) string    { return colorize(ansiDim, s) }
