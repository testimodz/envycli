// Package output menyediakan pewarnaan ANSI dan formatting tabel untuk CLI.
package output

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// stripANSI membuang semua kode escape ANSI dari s.
func stripANSI(s string) string {
	return ansiRe.ReplaceAllString(s, "")
}

// visibleWidth mengembalikan lebar tampilan teks tanpa kode warna ANSI.
func visibleWidth(s string) int {
	return len([]rune(stripANSI(s)))
}

const (
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Dim    = "\033[2m"
	Red    = "\033[31m"
	Green  = "\033[32m"
	Yellow = "\033[33m"
	Blue   = "\033[34m"
	Purple = "\033[35m"
	Cyan   = "\033[36m"
	Gray   = "\033[90m"
)

// ColorEnabled menentukan apakah kode ANSI ditulis ke output.
var ColorEnabled = detectColor()

func detectColor() bool {
	switch strings.ToLower(os.Getenv("ENVY_COLOR")) {
	case "always", "1", "true", "on":
		return true
	case "never", "0", "false", "off":
		return false
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// SetColor memaksa mode warna: auto | always | never.
func SetColor(mode string) {
	switch strings.ToLower(mode) {
	case "always":
		ColorEnabled = true
	case "never":
		ColorEnabled = false
	default:
		ColorEnabled = detectColor()
	}
}

// Colorize membungkus s dengan kode warna jika warna aktif.
func Colorize(color, s string) string {
	if !ColorEnabled {
		return s
	}
	return color + s + Reset
}

// Printf mencetak teks berformat ke w.
func Printf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, format, args...)
}

// Table merender tabel ASCII sederhana dengan lebar kolom otomatis.
func Table(w io.Writer, headers []string, rows [][]string) {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = visibleWidth(h)
	}
	for _, r := range rows {
		for i, c := range r {
			if i < len(widths) && visibleWidth(c) > widths[i] {
				widths[i] = visibleWidth(c)
			}
		}
	}
	line := func() {
		var b strings.Builder
		b.WriteString("+")
		for _, wd := range widths {
			b.WriteString(strings.Repeat("-", wd+2))
			b.WriteString("+")
		}
		fmt.Fprintln(w, b.String())
	}
	writeRow := func(cols []string) {
		var b strings.Builder
		b.WriteString("|")
		for i, wd := range widths {
			c := ""
			if i < len(cols) {
				c = cols[i]
			}
			b.WriteString(" " + c + strings.Repeat(" ", wd-visibleWidth(c)) + " |")
		}
		fmt.Fprintln(w, b.String())
	}
	line()
	writeRow(headers)
	line()
	for _, r := range rows {
		writeRow(r)
	}
	line()
}
