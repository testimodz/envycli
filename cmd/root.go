package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/adb"
	"github.com/testimodz/envy/internal/config"
	"github.com/testimodz/envy/internal/db"
	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/store"
)

var (
	flagDBURL  string
	flagADB    string
	flagJSON   bool
	flagColor  string
	flagWorker int
)

var rootCmd = &cobra.Command{
	Use:   "envy",
	Short: "Envy CLI Tool — Multi-Device ADB Automation & Logcat Streamer",
	Long: `Envy CLI Tool mengatur banyak HP Android sekaligus lewat USB/Wi-Fi ADB dari satu terminal.

  envy devices                  deteksi semua device yang terhubung (--long, --saved, --save)
  envy pair <ip:port> <kode>    pairing wireless debugging (tanpa binary adb)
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
  envy run scenario.yaml        jalankan scenario otomatis (install→launch→shell→pull)
  envy report --format html     export riwayat run ke CSV/JSON/HTML
  envy db migrate               jalankan migrasi PostgreSQL
  envy history                  lihat riwayat run (--kind, --since, --id)`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.Load()
		if flagDBURL != "" {
			cfg.DatabaseURL = flagDBURL
		}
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

// withDB membuka koneksi PostgreSQL, menjalankan migrasi, lalu memanggil fn.
func withDB(ctx context.Context, fn func(s *store.Store, pool *pgxpool.Pool) error) error {
	pool, err := db.Connect(ctx, getConfig().DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	return fn(store.New(pool), pool)
}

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
	rootCmd.PersistentFlags().StringVar(&flagDBURL, "db", "", "PostgreSQL DSN (default dari env DATABASE_URL)")
	rootCmd.PersistentFlags().StringVar(&flagADB, "adb", "", "path binary adb (default dari env ADB atau 'adb')")
	rootCmd.PersistentFlags().BoolVar(&flagJSON, "json", false, "output dalam format JSON")
	rootCmd.PersistentFlags().StringVar(&flagColor, "color", "", "mode warna: auto|always|never")
	rootCmd.PersistentFlags().IntVarP(&flagWorker, "workers", "w", 0, "batas job paralel (default 8)")
}
