// Package progress menampilkan progress bar live untuk transfer file multi-device.
package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"

	"github.com/testimodz/envy/internal/output"
)

const barWidth = 20

// Tracker menggambar beberapa progress bar sekaligus (satu per device/file)
// dan memperbaruinya di tempat pada terminal.
type Tracker struct {
	mu      sync.Mutex
	w       io.Writer
	enabled bool
	width   int
	order   []string
	bars    map[string]*Bar
	printed int
	last    time.Time
}

// Bar adalah satu progress bar.
type Bar struct {
	t       *Tracker
	key     string
	serial  string
	label   string
	total   int64
	cur     int64
	started time.Time
	done    bool
	failed  bool
	errMsg  string
}

// New membuat Tracker. Jika enabled=false (non-TTY / JSON / --no-progress),
// progress hanya dicetak satu baris saat selesai.
func New(w io.Writer, enabled bool) *Tracker {
	width := 120
	if f, ok := w.(*os.File); ok {
		if tw, _, err := term.GetSize(int(f.Fd())); err == nil && tw > 0 {
			width = tw
		}
	}
	return &Tracker{w: w, enabled: enabled, width: width, bars: map[string]*Bar{}}
}

// Start mendaftarkan progress bar baru dan menggambarnya.
func (t *Tracker) Start(key, serial, label string, total int64) *Bar {
	t.mu.Lock()
	defer t.mu.Unlock()
	b := &Bar{t: t, key: key, serial: serial, label: label, total: total, started: time.Now()}
	if _, exists := t.bars[key]; !exists {
		t.order = append(t.order, key)
	}
	t.bars[key] = b
	t.renderLocked(true)
	return b
}

// Set memperbarui jumlah byte yang sudah ditransfer.
func (b *Bar) Set(cur int64) {
	b.t.mu.Lock()
	defer b.t.mu.Unlock()
	if b.done {
		return
	}
	b.cur = cur
	if b.total > 0 && b.cur > b.total {
		b.cur = b.total
	}
	// Throttle redraw supaya tidak flicker.
	if time.Since(b.t.last) >= 80*time.Millisecond {
		b.t.renderLocked(true)
	}
}

// Finish menandai bar selesai dan menggambar state akhirnya.
func (b *Bar) Finish(err error) {
	b.t.mu.Lock()
	defer b.t.mu.Unlock()
	if b.done {
		return
	}
	b.done = true
	if err != nil {
		b.failed = true
		b.errMsg = err.Error()
	} else if b.total > 0 {
		b.cur = b.total
	}
	if !b.t.enabled {
		status := output.Colorize(output.Green, "OK")
		if b.failed {
			status = output.Colorize(output.Red, "FAILED")
		}
		fmt.Fprintf(b.t.w, "%s %s %s\n", b.serial, b.label, status)
		return
	}
	b.t.renderLocked(true)
}

// renderLocked menggambar ulang seluruh blok bar. Dipanggil dengan t.mu terkunci.
func (t *Tracker) renderLocked(force bool) {
	if !t.enabled || len(t.order) == 0 {
		return
	}
	if !force && time.Since(t.last) < 50*time.Millisecond {
		return
	}
	t.last = time.Now()
	var sb strings.Builder
	if t.printed > 0 {
		fmt.Fprintf(&sb, "\x1b[%dA", t.printed)
	}
	for _, key := range t.order {
		b := t.bars[key]
		sb.WriteString("\r\x1b[2K")
		sb.WriteString(t.formatLine(b))
		sb.WriteString("\n")
	}
	t.printed = len(t.order)
	_, _ = io.WriteString(t.w, sb.String())
}

func (t *Tracker) formatLine(b *Bar) string {
	status := ""
	if b.done {
		if b.failed {
			status = "  " + output.Colorize(output.Red, "FAILED")
		} else {
			status = "  " + output.Colorize(output.Green, "OK")
		}
	}
	prefix := output.Colorize(output.Cyan, b.serial) + "  "

	var pct int
	known := b.total > 0
	if known {
		pct = int(b.cur * 100 / b.total)
		if pct > 100 {
			pct = 100
		}
		if pct < 0 {
			pct = 0
		}
	}

	// Hitung ruang tersisa untuk nama file.
	fixed := len(b.serial) + 2 + barWidth + 2 + 12 + 2 + 22 + len(status) + 8
	name := b.label
	maxName := t.width - fixed
	if maxName < 12 {
		maxName = 12
	}
	if len([]rune(name)) > maxName {
		r := []rune(name)
		name = string(r[:maxName-1]) + "…"
	}

	if !known {
		// Ukuran tidak diketahui (mis. direktori): tampilkan byte berjalan.
		bar := output.Colorize(output.Yellow, "["+strings.Repeat("·", barWidth)+"]")
		info := humanBytes(b.cur)
		if b.done && !b.failed {
			info = humanBytes(b.cur)
		}
		line := fmt.Sprintf("%s%s %s %s  %s", prefix, name, bar, output.Colorize(output.Bold, "…"), info)
		return line + status
	}

	filled := pct * barWidth / 100
	barText := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
	barColor := output.Green
	if b.failed {
		barColor = output.Red
	} else if pct < 100 {
		barColor = output.Yellow
	}
	bar := output.Colorize(barColor, "["+barText+"]")
	pctStr := output.Colorize(output.Bold, fmt.Sprintf("%3d%%", pct))
	sizes := fmt.Sprintf("%s/%s", humanBytes(b.cur), humanBytes(b.total))
	return fmt.Sprintf("%s%s %s %s %s %s", prefix, name, bar, pctStr, sizes, "") + status
}

// humanBytes memformat ukuran byte menjadi B/KB/MB/GB.
func humanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	for _, u := range units {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.1f %s", v, u)
		}
	}
	return fmt.Sprintf("%.1f PB", v/1024)
}
