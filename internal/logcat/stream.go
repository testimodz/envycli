package logcat

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"regexp"
	"sync"
	"time"

	"github.com/testimodz/envy/internal/adb"
)

// Options mengatur stream logcat satu atau banyak device.
type Options struct {
	Serial    bool   // prefix serial di setiap baris
	Color     bool   // aktifkan pewarnaan
	MinLevel  string // V D I W E F A; kosong = semua
	Package   string // filter berdasarkan package (PID + substring)
	PIDs      []int  // filter PID manual (tanpa package)
	Grep      string // regex: hanya baris yang cocok
	Exclude   string // regex: buang baris yang cocok
	Crash     bool   // hanya baris crash/stacktrace
	OnSession func(serial, pkg string, pids []int, lines, filtered int64, started, ended time.Time)
}

// Run memulai logcat untuk setiap serial dan menulis baris yang lolos filter ke w.
// Fungsi blok sampai ctx dibatalkan (Ctrl+C) atau semua stream berakhir.
func Run(ctx context.Context, c *adb.Client, serials []string, w io.Writer, opts Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var writeMu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	var errOnce sync.Once
	setErr := func(err error) {
		if err != nil {
			errOnce.Do(func() { firstErr = err })
		}
	}

	minRank := 0
	if opts.MinLevel != "" {
		minRank = LevelRank(opts.MinLevel)
	}
	var grepRe, excludeRe *regexp.Regexp
	if opts.Grep != "" {
		re, err := regexp.Compile(opts.Grep)
		if err != nil {
			return fmt.Errorf("regex --grep tidak valid: %w", err)
		}
		grepRe = re
	}
	if opts.Exclude != "" {
		re, err := regexp.Compile(opts.Exclude)
		if err != nil {
			return fmt.Errorf("regex --exclude tidak valid: %w", err)
		}
		excludeRe = re
	}

	for _, serial := range serials {
		wg.Add(1)
		go func(serial string) {
			defer wg.Done()
			started := time.Now()
			var lines, filtered int64

			// pidSet dilindungi pidMu; poller menambah PID baru saat package restart.
			var pidMu sync.RWMutex
			pidSet := map[int]bool{}
			for _, p := range opts.PIDs {
				pidSet[p] = true
			}
			if opts.Package != "" {
				if found, err := c.PidOf(ctx, serial, opts.Package); err == nil {
					for _, p := range found {
						pidSet[p] = true
					}
				}
			}

			stream, err := c.StartLogcat(ctx, serial)
			if err != nil {
				setErr(err)
				return
			}
			defer stream.Close()

			pollDone := make(chan struct{})
			defer close(pollDone)
			if opts.Package != "" {
				go func() {
					ticker := time.NewTicker(2 * time.Second)
					defer ticker.Stop()
					for {
						select {
						case <-pollDone:
							return
						case <-ctx.Done():
							return
						case <-ticker.C:
							found, err := c.PidOf(ctx, serial, opts.Package)
							if err != nil || len(found) == 0 {
								continue
							}
							pidMu.Lock()
							for _, p := range found {
								pidSet[p] = true
							}
							pidMu.Unlock()
						}
					}
				}()
			}

			scanner := bufio.NewScanner(stream)
			scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
			for scanner.Scan() {
				raw := scanner.Text()
				lines++
				l, parsed := ParseLine(raw)
				pidMu.RLock()
				f := Filter{
					PIDs:    pidSet,
					Package: opts.Package,
					MinRank: minRank,
					Serial:  opts.Serial,
					Color:   opts.Color,
					Grep:    grepRe,
					Exclude: excludeRe,
					Crash:   opts.Crash,
				}
				matched := f.Pass(l, parsed)
				pidMu.RUnlock()
				if !matched {
					continue
				}
				filtered++
				out := f.Format(serial, l, parsed) + "\n"
				writeMu.Lock()
				_, _ = io.WriteString(w, out)
				writeMu.Unlock()
			}
			if err := scanner.Err(); err != nil && ctx.Err() == nil {
				setErr(err)
			}
			if opts.OnSession != nil {
				pidMu.RLock()
				pids := make([]int, 0, len(pidSet))
				for p := range pidSet {
					pids = append(pids, p)
				}
				pidMu.RUnlock()
				opts.OnSession(serial, opts.Package, pids, lines, filtered, started, time.Now())
			}
		}(serial)
	}
	wg.Wait()
	return firstErr
}
