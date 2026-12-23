package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/adb"
	"github.com/testimodz/envy/internal/device"
	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/run"
)

var (
	flagInstallReplace   bool
	flagInstallDowngrade bool
	flagInstallGrant     bool
	flagInstallTest      bool
	flagInstallDevices   []string
	flagInstallNoSave    bool
	flagInstallAPKsDir   string
	flagInstallSplit     bool
)

var installCmd = &cobra.Command{
	Use:   "install [app.apk...]",
	Short: "Install APK secara paralel ke semua device (atau device terpilih)",
	Args:  cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		// --apks-dir: tambahkan semua .apk di direktori (urut nama).
		if flagInstallAPKsDir != "" {
			entries, err := os.ReadDir(flagInstallAPKsDir)
			if err != nil {
				return fmt.Errorf("baca direktori APK: %w", err)
			}
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".apk") {
					args = append(args, filepath.Join(flagInstallAPKsDir, e.Name()))
				}
			}
			if len(args) == 0 {
				return fmt.Errorf("tidak ada file .apk di %s", flagInstallAPKsDir)
			}
		}

		if len(args) == 0 {
			return &invalidFlagError{msg: "berikan minimal satu file APK atau --apks-dir <dir>"}
		}

		for _, apk := range args {
			abs, err := filepath.Abs(apk)
			if err != nil {
				return err
			}
			st, err := os.Stat(abs)
			if err != nil {
				return fmt.Errorf("APK %s: %w", apk, err)
			}
			if st.IsDir() {
				return fmt.Errorf("APK %s adalah direktori", apk)
			}
		}

		c := newClient()
		devs, err := c.Devices(ctx)
		if err != nil {
			return err
		}
		targets, err := device.Resolve(devs, device.Filter{Serials: flagInstallDevices})
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		opts := adb.InstallOptions{Replace: flagInstallReplace, Downgrade: flagInstallDowngrade, Grant: flagInstallGrant, Test: flagInstallTest}
		apkAbs, _ := filepath.Abs(args[0])
		target := apkAbs
		if len(args) > 1 {
			target = fmt.Sprintf("%s (+%d lainnya)", filepath.Base(args[0]), len(args)-1)
		}

		// Satu run DB untuk seluruh batch APK.
		var runID int64
		useDB := !flagInstallNoSave && getConfig().DatabaseURL != ""
		if useDB {
			if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				id, err := s.StartRun(ctx, "install", target, map[string]any{"apks": args, "opts": opts})
				runID = id
				return err
			}); err != nil {
				return fmt.Errorf("catat run ke DB: %w", err)
			}
		}

		var allResults []run.Result
		exit := 0
		if flagInstallSplit {
			// Split APK: semua argumen dipasang sekaligus via install-multiple.
			absAPKs := make([]string, 0, len(args))
			for _, apk := range args {
				abs, _ := filepath.Abs(apk)
				absAPKs = append(absAPKs, abs)
			}
			results := run.Parallel(ctx, serials, getConfig().Concurrency, func(ctx context.Context, serial string) (string, error) {
				return c.InstallMultiple(ctx, serial, absAPKs, opts)
			})
			if flagJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(results)
			} else {
				printInstallResults(strings.Join(args, " + "), results)
			}
			if useDB {
				if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
					return s.FinishRun(ctx, runID, results)
				}); err != nil {
					return fmt.Errorf("simpan hasil run ke DB: %w", err)
				}
			}
			exitIfFailed(results)
			return nil
		}
		for _, apk := range args {
			abs, _ := filepath.Abs(apk)
			results := run.Parallel(ctx, serials, getConfig().Concurrency, func(ctx context.Context, serial string) (string, error) {
				return c.Install(ctx, serial, abs, opts)
			})
			for i := range results {
				results[i].Serial = apkLabel(apk) + " -> " + results[i].Serial
			}
			allResults = append(allResults, results...)
			if flagJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(results)
			} else {
				printInstallResults(apk, results)
			}
			if run.Summarize(results).Failed > 0 {
				exit = 1
			}
		}

		if useDB {
			if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				return s.FinishRun(ctx, runID, allResults)
			}); err != nil {
				return fmt.Errorf("simpan hasil run ke DB: %w", err)
			}
		}
		if exit != 0 {
			os.Exit(exit)
		}
		return nil
	},
}

func apkLabel(path string) string { return filepath.Base(path) }

func printInstallResults(apk string, results []run.Result) {
	fmt.Printf("\n%s %s\n", output.Colorize(output.Bold, "APK:"), apk)
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		status := output.Colorize(output.Green, "OK")
		if !r.OK() {
			status = output.Colorize(output.Red, "FAILED")
		}
		msg := "Success"
		if !r.OK() {
			msg = lastLine(r.ErrorMsg)
		}
		rows = append(rows, []string{r.Serial, status, fmt.Sprintf("%.1fs", r.Duration.Seconds()), msg})
	}
	output.Table(os.Stdout, []string{"SERIAL", "STATUS", "DURASI", "KETERANGAN"}, rows)
	sum := run.Summarize(results)
	fmt.Printf("%s %d/%d device berhasil\n", output.Colorize(output.Bold, "Ringkasan:"), sum.OK, sum.Total)
}

func init() {
	installCmd.Flags().BoolVarP(&flagInstallReplace, "replace", "r", true, "pasang ulang jika aplikasi sudah ada (-r)")
	installCmd.Flags().BoolVarP(&flagInstallDowngrade, "downgrade", "d", false, "izinkan downgrade versi (-d)")
	installCmd.Flags().BoolVarP(&flagInstallGrant, "grant", "g", false, "berikan semua izin runtime (-g)")
	installCmd.Flags().BoolVarP(&flagInstallTest, "test", "t", false, "izinkan APK test (-t)")
	installCmd.Flags().StringSliceVar(&flagInstallDevices, "device", nil, "batasi ke serial device tertentu")
	installCmd.Flags().BoolVar(&flagInstallNoSave, "no-save", false, "jangan catat run ke PostgreSQL")
	installCmd.Flags().StringVar(&flagInstallAPKsDir, "apks-dir", "", "install semua file .apk di direktori ini")
	installCmd.Flags().BoolVar(&flagInstallSplit, "split", false, "pasang semua APK sebagai satu split APK (install-multiple)")
	rootCmd.AddCommand(installCmd)
}
