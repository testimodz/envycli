package adb

import "testing"

func TestParseProgressLine(t *testing.T) {
	cases := []struct {
		line string
		pct  int
		ok   bool
	}{
		{"[ 45%] /sdcard/Download/app.apk", 45, true},
		{"[100%] /sdcard/Download/app.apk", 100, true},
		{"[  0%] /data/local/tmp/x", 0, true},
		{"app.apk: 72%", 72, true},
		{"something: 33%", 33, true},
		{"1 file pulled, 0 skipped.", 0, false},
		{"Performing Streamed Install", 0, false},
		{"", 0, false},
		{"[ 150%] weird", 0, false},
	}
	for _, c := range cases {
		p, ok := ParseProgressLine(c.line)
		if ok != c.ok || (ok && p != c.pct) {
			t.Errorf("ParseProgressLine(%q) = (%d,%v), want (%d,%v)", c.line, p, ok, c.pct, c.ok)
		}
	}
}
