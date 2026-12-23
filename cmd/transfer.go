package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/testimodz/envycli/internal/device"
	"github.com/testimodz/envycli/internal/output"
	"github.com/testimodz/envycli/internal/run"
)

var (
	flagPullDevices []string
	flagPullOutDir  string
	flagPullNoSave  bool
)

var pullCmd = &cobra.Command{
	Use:   "pull <remote-path> [local-dir]",
	Short: "Tarik file/direktori dari semua device secara paralel",
	Long: `Menjalankan adb pull dari setiap device online.

Jika local-dir diberikan, file disimpan ke <local-dir>/<serial>/<basename> agar
tidak saling menimpa antar device. Jika tidak, default ke ./pulled/<serial>/.

Contoh:
  envycli pull /sdcard/Download/laporan.pdf ./library
  envycli pull /data/local/tmp/` + "`ls`" + ` --device SERIAL1`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		remote := args[0]
		baseDir := flagPullOutDir
		if len(args) == 2 {
			baseDir = args[1]
		}
		if baseDir == "" {
			baseDir = "pulled"
		}
		baseDir, err := filepath.Abs(baseDir)
		if err != nil {
			return err
		}

		c := newClient()
		devs, err := c.Devices(ctx)
		if err != nil {
			return err
		}
		targets, err := device.Resolve(devs, device.Filter{Serials: flagPullDevices})
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		var runID int64
		useDB := !flagPullNoSave && getConfig().DatabaseURL != ""
		if useDB {
			if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				id, err := s.StartRun(ctx, "pull", remote, map[string]any{"local": baseDir})
				runID = id
				return err
			}); err != nil {
				return fmt.Errorf("catat run ke DB: %w", err)
			}
		}

		results := run.Parallel(ctx, serials, getConfig().Concurrency, func(ctx context.Context, serial string) (string, error) {
			dest := filepath.Join(baseDir, serial)
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return "", err
			}
			return c.Pull(ctx, serial, remote, dest)
		})

		if flagJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(results)
		} else {
			printResults("PULL", remote, baseDir, results)
		}

		if useDB {
			if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				return s.FinishRun(ctx, runID, results)
			}); err != nil {
				return fmt.Errorf("simpan hasil run ke DB: %w", err)
			}
		}
		if run.Summarize(results).Failed > 0 {
			os.Exit(1)
		}
		return nil
	},
}

var (
	flagPushDevices []string
	flagPushNoSave  bool
)

var pushCmd = &cobra.Command{
	Use:   "push <local-path> <remote-path>",
	Short: "Kirim file ke semua device secara paralel",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		local, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		if _, err := os.Stat(local); err != nil {
			return fmt.Errorf("file lokal %s: %w", args[0], err)
		}
		remote := args[1]

		c := newClient()
		devs, err := c.Devices(ctx)
		if err != nil {
			return err
		}
		targets, err := device.Resolve(devs, device.Filter{Serials: flagPushDevices})
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		var runID int64
		useDB := !flagPushNoSave && getConfig().DatabaseURL != ""
		if useDB {
			if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				id, err := s.StartRun(ctx, "push", remote, map[string]any{"local": local})
				runID = id
				return err
			}); err != nil {
				return fmt.Errorf("catat run ke DB: %w", err)
			}
		}

		results := run.Parallel(ctx, serials, getConfig().Concurrency, func(ctx context.Context, serial string) (string, error) {
			return c.Push(ctx, serial, local, remote)
		})

		if flagJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(results)
		} else {
			printResults("PUSH", local, remote, results)
		}

		if useDB {
			if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				return s.FinishRun(ctx, runID, results)
			}); err != nil {
				return fmt.Errorf("simpan hasil run ke DB: %w", err)
			}
		}
		if run.Summarize(results).Failed > 0 {
			os.Exit(1)
		}
		return nil
	},
}

func printResults(kind, src, dst string, results []run.Result) {
	fmt.Printf("%s %s -> %s\n", output.Colorize(output.Bold, kind), src, dst)
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		status := output.Colorize(output.Green, "OK")
		detail := lastLine(r.Output)
		if !r.OK() {
			status = output.Colorize(output.Red, "FAILED")
			detail = lastLine(r.ErrorMsg)
		}
		rows = append(rows, []string{r.Serial, status, fmt.Sprintf("%.1fs", r.Duration.Seconds()), detail})
	}
	output.Table(os.Stdout, []string{"SERIAL", "STATUS", "DURASI", "KETERANGAN"}, rows)
	sum := run.Summarize(results)
	fmt.Printf("%s %d/%d device berhasil\n", output.Colorize(output.Bold, "Ringkasan:"), sum.OK, sum.Total)
}

func init() {
	pullCmd.Flags().StringSliceVarP(&flagPullDevices, "device", "d", nil, "batasi ke serial device tertentu")
	pullCmd.Flags().StringVarP(&flagPullOutDir, "out", "o", "", "direktori output lokal (default ./pulled)")
	pullCmd.Flags().BoolVar(&flagPullNoSave, "no-save", false, "jangan catat run ke PostgreSQL")
	pushCmd.Flags().StringSliceVarP(&flagPushDevices, "device", "d", nil, "batasi ke serial device tertentu")
	pushCmd.Flags().BoolVar(&flagPushNoSave, "no-save", false, "jangan catat run ke PostgreSQL")
	rootCmd.AddCommand(pullCmd, pushCmd)
}
