package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/testimodz/envy/internal/adb"
	"github.com/testimodz/envy/internal/device"
	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/run"
)

func serialsOf(devs []adb.Device) []string {
	out := make([]string, 0, len(devs))
	for _, d := range devs {
		out = append(out, d.Serial)
	}
	return out
}

func splitLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func lastLine(s string) string {
	lines := splitLines(s)
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

// resolveTargets mendeteksi device via adb dan memfilter sesuai --device.
func resolveTargets(ctx context.Context, c *adb.Client, serials []string) ([]adb.Device, error) {
	devs, err := c.Devices(ctx)
	if err != nil {
		return nil, err
	}
	return device.Resolve(devs, device.Filter{Serials: serials})
}

// parallelAction menjalankan job ke semua serial dan mencetak tabel hasil.
func parallelAction(ctx context.Context, serials []string, job run.Job, title string) []run.Result {
	results := run.Parallel(ctx, serials, getConfig().Concurrency, job)

	if flagJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(results)
	} else {
		printActionResults(title, results)
	}
	return results
}

func printActionResults(title string, results []run.Result) {
	if title != "" {
		fmt.Printf("\n%s %s\n", output.Colorize(output.Bold, "Aksi:"), title)
	}
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		status := output.Colorize(output.Green, "OK")
		detail := firstNonEmptyLine(r.Output)
		if !r.OK() {
			status = output.Colorize(output.Red, "FAILED")
			detail = lastLine(r.ErrorMsg)
			if detail == "" {
				detail = lastLine(r.Output)
			}
		}
		rows = append(rows, []string{r.Serial, status, fmt.Sprintf("%.1fs", r.Duration.Seconds()), detail})
	}
	output.Table(os.Stdout, []string{"SERIAL", "STATUS", "DURASI", "KETERANGAN"}, rows)
	sum := run.Summarize(results)
	fmt.Printf("%s %d/%d device berhasil\n", output.Colorize(output.Bold, "Ringkasan:"), sum.OK, sum.Total)
}

func firstNonEmptyLine(s string) string {
	lines := splitLines(s)
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

// exitIfFailed keluar dengan kode 1 bila ada device yang gagal.
func exitIfFailed(results []run.Result) {
	if run.Summarize(results).Failed > 0 {
		os.Exit(1)
	}
}

// humanBytes memformat ukuran byte untuk tampilan.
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
