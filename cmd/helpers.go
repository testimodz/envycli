package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/testimodz/envy/internal/adb"
	"github.com/testimodz/envy/internal/device"
	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/run"
	"github.com/testimodz/envy/internal/store"
)

type storeAlias = store.Store
type poolAlias = pgxpool.Pool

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

// resolveAddr mengubah nama alias menjadi serial asli jika cocok di PostgreSQL,
// selain itu mengembalikan alamat asli. Dipakai untuk connect/disconnect.
func resolveAddr(ctx context.Context, addr string) string {
	if getConfig().DatabaseURL == "" {
		return addr
	}
	var serials []string
	var err error
	err = withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
		serials, err = s.ResolveAlias(ctx, addr)
		return err
	})
	if err != nil || len(serials) == 0 {
		return addr
	}
	return serials[0]
}

// resolveSerials mengubah daftar serial (atau nama alias) menjadi daftar serial
// aktual. Jika suatu item cocok nama alias di PostgreSQL, member serial-nya
// yang digunakan. Selain itu item dianggap serial langsung.
func resolveSerials(ctx context.Context, serials []string) ([]string, error) {
	if len(serials) == 0 {
		return nil, nil
	}
	var out []string
	useDB := getConfig().DatabaseURL != ""
	var aliases map[string][]string
	if useDB {
		if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			al, err := s.ListAliases(ctx)
			if err != nil {
				return err
			}
			aliases = map[string][]string{}
			for _, a := range al {
				aliases[a.Name] = a.Serials
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	for _, s := range serials {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if useDB {
			if members, ok := aliases[s]; ok && len(members) > 0 {
				out = append(out, members...)
				continue
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// resolveTargets mendeteksi device via adb dan memfilter sesuai --device (atau nama alias).
func resolveTargets(ctx context.Context, c *adb.Client, serials []string) ([]adb.Device, error) {
	resolved, err := resolveSerials(ctx, serials)
	if err != nil {
		return nil, err
	}
	devs, err := c.Devices(ctx)
	if err != nil {
		return nil, err
	}
	return device.Resolve(devs, device.Filter{Serials: resolved})
}

// parallelAction menjalankan job ke semua serial, mencetak tabel hasil, dan
// mencatat run ke PostgreSQL (kecuali noSave atau DATABASE_URL kosong).
// Mengembalikan jumlah device yang gagal.
func parallelAction(ctx context.Context, kind, target string, args any, serials []string, noSave bool, job run.Job, title string) ([]run.Result, error) {
	var runID int64
	useDB := !noSave && getConfig().DatabaseURL != ""
	if useDB {
		if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			id, err := s.StartRun(ctx, kind, target, args)
			runID = id
			return err
		}); err != nil {
			return nil, fmt.Errorf("catat run ke DB: %w", err)
		}
	}

	results := run.Parallel(ctx, serials, getConfig().Concurrency, job)

	if flagJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(results)
	} else {
		printActionResults(title, results)
	}

	if useDB {
		if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			return s.FinishRun(ctx, runID, results)
		}); err != nil {
			return results, fmt.Errorf("simpan hasil run ke DB: %w", err)
		}
	}
	return results, nil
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
