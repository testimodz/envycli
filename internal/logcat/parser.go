// Package logcat mem-parsing, memfilter, dan mewarnai output adb logcat.
package logcat

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/testimodz/envy/internal/output"
)

// Line adalah satu baris logcat format threadtime.
type Line struct {
	Date    string
	Time    string
	PID     int
	TID     int
	Level   string // V D I W E F A
	Tag     string
	Message string
	Raw     string
}

// threadtimeRegex mem-parsing: "12-23 08:16:01.123  1234  5678 D Tag: message"
var threadtimeRegex = regexp.MustCompile(`^(\d\d-\d\d)\s+(\d\d:\d\d:\d\d\.\d+)\s+(\d+)\s+(\d+)\s+([VDIWEFA])\s+(.*?)\s*:\s?(.*)$`)

// ParseLine mem-parsing satu baris threadtime. ok=false jika format tidak dikenal.
func ParseLine(raw string) (Line, bool) {
	m := threadtimeRegex.FindStringSubmatch(raw)
	if m == nil {
		return Line{Raw: raw}, false
	}
	var pid, tid int
	fmt.Sscanf(m[3], "%d", &pid)
	fmt.Sscanf(m[4], "%d", &tid)
	return Line{
		Date:    m[1],
		Time:    m[2],
		PID:     pid,
		TID:     tid,
		Level:   m[5],
		Tag:     strings.TrimSpace(m[6]),
		Message: m[7],
		Raw:     raw,
	}, true
}

// LevelRank mengembalikan urutan prioritas level (V=0 .. F=5, A=6).
func LevelRank(level string) int {
	switch level {
	case "V":
		return 0
	case "D":
		return 1
	case "I":
		return 2
	case "W":
		return 3
	case "E":
		return 4
	case "F":
		return 5
	case "A":
		return 6
	}
	return 0
}

// Filter menentukan baris log yang ditampilkan.
type Filter struct {
	PIDs    map[int]bool   // cocokkan berdasarkan PID
	Package string         // cocokkan substring package (untuk baris sistem yang menyebut package)
	MinRank int            // level minimum (0 = semua)
	Serial  bool           // tampilkan prefix serial device
	Color   bool           // warnai output
	Grep    *regexp.Regexp // hanya baris yang cocok regex (raw)
	Exclude *regexp.Regexp // buang baris yang cocok regex (raw)
	Crash   bool           // hanya baris yang tampak seperti crash/stacktrace
}

// IsCrashLine melaporkan apakah baris tampak seperti crash: FATAL EXCEPTION,
// AndroidRuntime, "beginning of crash", signal, atau baris stacktrace ("at ...").
func IsCrashLine(l Line, parsed bool) bool {
	raw := l.Raw
	if strings.Contains(raw, "FATAL EXCEPTION") || strings.Contains(raw, "beginning of crash") ||
		strings.Contains(raw, "AndroidRuntime") || strings.Contains(raw, "Fatal signal") ||
		strings.Contains(raw, "SIGSEGV") || strings.Contains(raw, "SIGABRT") {
		return true
	}
	if parsed && (l.Level == "F" || l.Level == "A") {
		return true
	}
	if strings.HasPrefix(strings.TrimSpace(raw), "at ") && strings.Contains(raw, "(") {
		return true
	}
	if strings.HasPrefix(strings.TrimSpace(raw), "Caused by:") {
		return true
	}
	return false
}

// Match melaporkan apakah baris lolos filter.
func (f Filter) Match(l Line, parsed bool) bool {
	if f.MinRank > 0 {
		if !parsed || LevelRank(l.Level) < f.MinRank {
			return false
		}
	}
	if len(f.PIDs) == 0 && f.Package == "" {
		return true
	}
	if parsed && f.PIDs[l.PID] {
		return true
	}
	if f.Package != "" && strings.Contains(l.Raw, f.Package) {
		return true
	}
	return false
}

// Pass melaporkan apakah baris lolos seluruh filter (termasuk grep/exclude/crash).
func (f Filter) Pass(l Line, parsed bool) bool {
	if f.Crash && !IsCrashLine(l, parsed) {
		return false
	}
	if f.Grep != nil && !f.Grep.MatchString(l.Raw) {
		return false
	}
	if f.Exclude != nil && f.Exclude.MatchString(l.Raw) {
		return false
	}
	if len(f.PIDs) > 0 && len(f.PIDs) != 0 {
		// PID filter eksplisit: hanya cocok lewat PID (atau package bila diisi).
		if f.Package == "" && !(parsed && f.PIDs[l.PID]) {
			return false
		}
	}
	return f.Match(l, parsed)
}

// Format mengembalikan baris siap tampil dengan warna level dan tag.
func (f Filter) Format(serial string, l Line, parsed bool) string {
	prefix := ""
	if f.Serial && serial != "" {
		prefix = output.Colorize(output.Gray, "["+serial+"] ")
	}
	if !parsed {
		return prefix + l.Raw
	}
	if !f.Color || !output.ColorEnabled {
		return fmt.Sprintf("%s%s %s %5d %5d %s %s: %s", prefix, l.Date, l.Time, l.PID, l.TID, l.Level, l.Tag, l.Message)
	}
	levelColor := map[string]string{
		"V": output.Gray,
		"D": output.Blue,
		"I": output.Green,
		"W": output.Yellow,
		"E": output.Red,
		"F": output.Red + output.Bold,
		"A": output.Purple + output.Bold,
	}[l.Level]
	msg := l.Message
	if l.Level == "E" || l.Level == "F" || l.Level == "A" {
		msg = output.Colorize(levelColor, msg)
	}
	return fmt.Sprintf("%s%s %s %s %s %s %s: %s",
		prefix,
		output.Colorize(output.Gray, l.Date),
		output.Colorize(output.Gray, l.Time),
		output.Colorize(output.Gray, fmt.Sprintf("%5d", l.PID)),
		output.Colorize(output.Gray, fmt.Sprintf("%5d", l.TID)),
		output.Colorize(levelColor+output.Bold, l.Level),
		output.Colorize(output.Cyan, l.Tag),
		msg,
	)
}
