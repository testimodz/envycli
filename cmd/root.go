package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/adb"
	"github.com/testimodz/envy/internal/config"
	"github.com/testimodz/envy/internal/output"
)

var (
	flagADB    string
	flagJSON   bool
	flagColor  string
	flagWorker int
)

var rootCmd = &cobra.Command{
	Use:   "envy",
	Short: "Envy CLI Tool — Multi-Device ADB Automation & Logcat Streamer",
	Long: `Envy CLI Tool mengatur banyak HP Android sekaligus lewat USB/Wi-Fi ADB dari satu terminal.

  envy devices                  deteksi semua device yang terhubung (--long)
  envy connect / disconnect      sambungkan / putuskan device Wi-Fi ADB
  envy info / doctor / watch    detail device, cek setup, pantau hot-plug
  envy install app.apk          install APK paralel (--apks-dir, --split)
  envy uninstall|launch|stop|clear <pkg>   kelola aplikasi di semua device
  envy apps [--diff]            daftar package + bandingkan versi antar device
  envy logcat --package com.x   stream logcat terfilter + berwarna (--grep/--exclude/--crash/--to-file)
  envy shell "pm list packages" jalankan perintah shell serentak
  envy pull /sdcard/file .      tarik file dari semua device (progress bar)
  envy push local.txt /sdcard/  kirim file ke semua device (progress bar)
  envy screencap / record       screenshot / screenrecord paralel
  envy bugreport / dumpsys      ambil bugreport / dumpsys serentak
  envy reboot / wifi / wait     reboot, aktifkan ADB Wi-Fi, tunggu device online
  envy input tap 500 1000       kirim input event ke semua device
  envy perm grant <pkg> <perm>  atur izin runtime aplikasi
  envy open https://example.com buka URL / deep link
  envy run scenario.yaml        jalankan scenario otomatis (install→launch→shell→pull)`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.Load()
		if flagADB != "" {
			cfg.ADBPath = flagADB
		}
		if flagWorker > 0 {
			cfg.Concurrency = flagWorker
		}
		if flagColor != "" {
			cfg.Color = flagColor
		}
		output.SetColor(cfg.Color)
		setRuntime(cfg)
		return nil
	},
}

var runtimeCfg config.Config

func setRuntime(c config.Config) { runtimeCfg = c }

func getConfig() config.Config { return runtimeCfg }

// newClient membuat adb.Client sesuai konfigurasi.
func newClient() *adb.Client { return adb.New(getConfig().ADBPath) }

// signalContext mengembalikan context yang dibatalkan saat SIGINT/SIGTERM.
func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// Execute menjalankan root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		fmt.Fprintln(os.Stderr, output.Colorize(output.Red, "error: "+err.Error()))
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&flagADB, "adb", "", "path binary adb (default dari env ADB atau 'adb')")
	rootCmd.PersistentFlags().BoolVar(&flagJSON, "json", false, "output dalam format JSON")
	rootCmd.PersistentFlags().StringVar(&flagColor, "color", "", "mode warna: auto|always|never")
	rootCmd.PersistentFlags().IntVarP(&flagWorker, "workers", "w", 0, "batas job paralel (default 8)")
}
