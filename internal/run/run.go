// Package run mengeksekusi pekerjaan paralel ke banyak device dengan batas konkurensi.
package run

import (
	"context"
	"sync"
	"time"

	"github.com/testimodz/envycli/internal/adb"
)

// Result adalah hasil satu job pada satu device.
type Result struct {
	Serial   string        `json:"serial"`
	Output   string        `json:"output"`
	Err      error         `json:"-"`
	ErrorMsg string        `json:"error,omitempty"`
	ExitCode int           `json:"exit_code"`
	Duration time.Duration `json:"duration_ms"`
}

// OK melaporkan apakah job berhasil.
func (r Result) OK() bool { return r.Err == nil }

// Job adalah pekerjaan untuk satu device.
type Job func(ctx context.Context, serial string) (string, error)

// Parallel menjalankan job untuk setiap serial dengan maksimal `concurrency`
// goroutine aktif. Urutan hasil mengikuti urutan serial.
func Parallel(ctx context.Context, serials []string, concurrency int, job Job) []Result {
	if concurrency <= 0 {
		concurrency = 8
	}
	if concurrency > len(serials) {
		concurrency = len(serials)
	}
	results := make([]Result, len(serials))
	if len(serials) == 0 {
		return results
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, serial := range serials {
		wg.Add(1)
		go func(i int, serial string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			start := time.Now()
			out, err := job(ctx, serial)
			res := Result{
				Serial:   serial,
				Output:   out,
				Err:      err,
				Duration: time.Since(start),
				ExitCode: adb.ExitCodeOf(err),
			}
			if err != nil {
				res.ErrorMsg = err.Error()
			}
			results[i] = res
		}(i, serial)
	}
	wg.Wait()
	return results
}

// Summary merangkum jumlah sukses/gagal.
type Summary struct {
	Total  int
	OK     int
	Failed int
}

// Summarize menghitung ringkasan dari hasil.
func Summarize(results []Result) Summary {
	s := Summary{Total: len(results)}
	for _, r := range results {
		if r.OK() {
			s.OK++
		} else {
			s.Failed++
		}
	}
	return s
}
