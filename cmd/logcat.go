package cmd

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/testimodz/envycli/internal/device"
	"github.com/testimodz/envycli/internal/logcat"
	"github.com/testimodz/envycli/internal/output"
)

var (
	flagLogcatPackage  string
	flagLogcatLevel    string
	flagLogcatDevices  []string
	flagLogcatNoSerial bool
	flagLogcatNoColor  bool
	flagLogcatNoSave   bool
)

var logcatCmd = &cobra.Command{
	Use:   "logcat",
	Short: "Stream logcat multi-device dengan filter package/PID dan warna rapi",
	Long: `Stream adb logcat dari semua device online (atau --device tertentu).

Filter --package mencari PID package di setiap device (pidof + fallback ps),
lalu menampilkan baris dengan PID tersebut plus baris yang menyebut nama package.
PID dipoll ulang tiap 2 detik sehingga tetap mengikuti package yang restart.

Tekan Ctrl+C untuk berhenti; sesi tercatat ke PostgreSQL.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		level := strings.ToUpper(strings.TrimSpace(flagLogcatLevel))
		switch level {
		case "", "V", "D", "I", "W", "E", "F", "A":
		default:
			return &invalidFlagError{msg: "--level harus salah satu dari V, D, I, W, E, F, A"}
		}

		c := newClient()
		devs, err := c.Devices(ctx)
		if err != nil {
			return err
		}
		targets, err := device.Resolve(devs, device.Filter{Serials: flagLogcatDevices})
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		useDB := !flagLogcatNoSave && getConfig().DatabaseURL != ""
		opts := logcat.Options{
			Serial:   !flagLogcatNoSerial && len(serials) > 1,
			Color:    !flagLogcatNoColor && output.ColorEnabled,
			MinLevel: level,
			Package:  strings.TrimSpace(flagLogcatPackage),
		}
		if useDB {
			opts.OnSession = func(serial, pkg string, pids []int, lines, filtered int64, started, ended time.Time) {
				// Context sudah dibatalkan saat Ctrl+C, jadi pakai context baru.
				sctx, scancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer scancel()
				_ = withDB(sctx, func(s *storeAlias, _ *poolAlias) error {
					return s.RecordLogcatSession(sctx, serial, pkg, pids, lines, filtered, started, ended)
				})
			}
		}
		if err := logcat.Run(ctx, c, serials, os.Stdout, opts); err != nil && ctx.Err() == nil {
			return err
		}
		return nil
	},
}

type invalidFlagError struct{ msg string }

func (e *invalidFlagError) Error() string { return e.msg }

func init() {
	logcatCmd.Flags().StringVarP(&flagLogcatPackage, "package", "p", "", "filter log berdasarkan package (mis. com.whatsapp)")
	logcatCmd.Flags().StringVar(&flagLogcatLevel, "level", "", "level minimum: V|D|I|W|E|F|A")
	logcatCmd.Flags().StringSliceVarP(&flagLogcatDevices, "device", "d", nil, "batasi ke serial device tertentu (boleh diulang)")
	logcatCmd.Flags().BoolVar(&flagLogcatNoSerial, "no-serial", false, "sembunyikan prefix serial device")
	logcatCmd.Flags().BoolVar(&flagLogcatNoColor, "no-color", false, "matikan warna")
	logcatCmd.Flags().BoolVar(&flagLogcatNoSave, "no-save", false, "jangan simpan sesi ke PostgreSQL")
	rootCmd.AddCommand(logcatCmd)
}
