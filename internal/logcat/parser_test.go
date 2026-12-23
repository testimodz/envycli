package logcat

import (
	"regexp"
	"strings"
	"testing"

	"github.com/testimodz/envy/internal/output"
)

func TestParseLine(t *testing.T) {
	raw := "12-23 08:16:01.123  1234  5678 E MyTag: something failed: code=5"
	l, ok := ParseLine(raw)
	if !ok {
		t.Fatal("expected parse success")
	}
	if l.Date != "12-23" || l.Time != "08:16:01.123" || l.PID != 1234 || l.TID != 5678 || l.Level != "E" || l.Tag != "MyTag" || l.Message != "something failed: code=5" {
		t.Fatalf("unexpected parse: %+v", l)
	}
	if _, ok := ParseLine("--------- beginning of main"); ok {
		t.Fatal("header line should not parse")
	}
}

func TestFilterMatch(t *testing.T) {
	line, _ := ParseLine("12-23 08:16:01.123  1234  5678 W MyTag: hello com.example.app world")
	// Cocok lewat PID.
	f := Filter{PIDs: map[int]bool{1234: true}}
	if !f.Match(line, true) {
		t.Error("expected PID match")
	}
	// Cocok lewat substring package.
	f = Filter{Package: "com.example.app"}
	if !f.Match(line, true) {
		t.Error("expected package substring match")
	}
	// Tidak cocok.
	f = Filter{PIDs: map[int]bool{9999: true}, Package: "com.other"}
	if f.Match(line, true) {
		t.Error("expected no match")
	}
	// Level minimum.
	f = Filter{MinRank: LevelRank("E")}
	if f.Match(line, true) {
		t.Error("W should be filtered out when MinRank=E")
	}
	// Unparsed line tetap lolos bila hanya filter level yang aktif.
	f = Filter{MinRank: 0}
	if !f.Match(Line{Raw: "garbage"}, false) {
		t.Error("expected unparsed line to pass with no filter")
	}
}

func TestFormatColor(t *testing.T) {
	line, _ := ParseLine("12-23 08:16:01.123  1234  5678 E MyTag: boom")
	f := Filter{Serial: true, Color: true}
	out := f.Format("SERIAL1", line, true)
	if !strings.Contains(out, "SERIAL1") || !strings.Contains(out, "MyTag") || !strings.Contains(out, "boom") {
		t.Fatalf("unexpected format: %q", out)
	}
	// Tanpa warna harus plain.
	old := output.ColorEnabled
	output.ColorEnabled = false
	defer func() { output.ColorEnabled = old }()
	out = f.Format("SERIAL1", line, true)
	if strings.Contains(out, "\033[") {
		t.Fatalf("expected no ANSI codes: %q", out)
	}
}

func TestPassFilters(t *testing.T) {
	line, _ := ParseLine("12-23 08:16:01.123  1234  5678 E MyTag: FATAL EXCEPTION boom")
	f := Filter{Crash: true}
	if !f.Pass(line, true) {
		t.Error("expected crash line to pass")
	}
	normal, _ := ParseLine("12-23 08:16:01.123  1234  5678 I MyTag: hello")
	if f.Pass(normal, true) {
		t.Error("normal line should not pass --crash")
	}
	f = Filter{Grep: regexp.MustCompile("boom")}
	if !f.Pass(line, true) || f.Pass(normal, true) {
		t.Error("grep filter mismatch")
	}
	f = Filter{Exclude: regexp.MustCompile("boom")}
	if f.Pass(line, true) || !f.Pass(normal, true) {
		t.Error("exclude filter mismatch")
	}
	// PID manual tanpa package.
	f = Filter{PIDs: map[int]bool{1234: true}}
	if !f.Pass(normal, true) {
		t.Error("expected manual PID match")
	}
	f = Filter{PIDs: map[int]bool{9999: true}}
	if f.Pass(normal, true) {
		t.Error("expected manual PID mismatch")
	}
}
