package progress

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestHumanBytes(t *testing.T) {
	cases := map[int64]string{
		0:                "0 B",
		512:              "512 B",
		1024:             "1.0 KB",
		1536:             "1.5 KB",
		10 * 1024 * 1024: "10.0 MB",
	}
	for in, want := range cases {
		if got := humanBytes(in); got != want {
			t.Errorf("humanBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestTrackerEnabledDrawsPercentAndName(t *testing.T) {
	var buf bytes.Buffer
	tr := New(&buf, true)
	b := tr.Start("s1", "SERIAL1", "laporan.pdf", 1000)
	b.Set(500)
	b.Set(1000)
	b.Finish(nil)

	out := buf.String()
	if !strings.Contains(out, "laporan.pdf") {
		t.Errorf("output missing filename: %q", out)
	}
	if !strings.Contains(out, "100%") {
		t.Errorf("output missing percent: %q", out)
	}
	if !strings.Contains(out, "SERIAL1") {
		t.Errorf("output missing serial: %q", out)
	}
	if !strings.Contains(out, "\x1b[2K") {
		t.Errorf("expected in-place redraw escape codes")
	}
}

func TestTrackerDisabledPrintsCompletionLine(t *testing.T) {
	var buf bytes.Buffer
	tr := New(&buf, false)
	b := tr.Start("s1", "SERIAL1", "file.bin", 10)
	b.Set(5)
	b.Finish(errors.New("boom"))
	out := buf.String()
	if !strings.Contains(out, "SERIAL1") || !strings.Contains(out, "file.bin") || !strings.Contains(out, "FAILED") {
		t.Errorf("unexpected output: %q", out)
	}
	if strings.Contains(out, "\x1b[2K") {
		t.Errorf("disabled tracker should not emit live escape codes: %q", out)
	}
}

func TestUnknownTotalIndeterminate(t *testing.T) {
	var buf bytes.Buffer
	tr := New(&buf, true)
	b := tr.Start("s1", "SERIAL1", "folder", 0)
	b.Set(2048)
	b.Finish(nil)
	out := buf.String()
	if !strings.Contains(out, "folder") || !strings.Contains(out, "2.0 KB") {
		t.Errorf("unexpected output: %q", out)
	}
}
