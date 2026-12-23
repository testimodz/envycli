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

	"github.com/testimodz/envycli/internal/adb"
	"github.com/testimodz/envycli/internal/config"
	"github.com/testimodz/envycli/internal/db"
	"github.com/testimodz/envycli/internal/output"
	"github.com/testimodz/envycli/internal/store"
)

var (
	flagDBURL  string
	flagADB    string
	flagJSON   bool
	flagColor  string
	flagWorker int
)

var rootCmd = &cobra.Command{
	Use:   "envycli",
	Short: "Envy CLI Tool — Multi-Device ADB Automation & Logcat Streamer",
	Long: `Envy CLI Tool mengatur banyak HP Android sekaligus lewat USB/Wi-Fi ADB dari satu terminal.

  envycli devices                  deteksi semua device yang terhubung
  envycli install app.apk          install APK paralel ke semua device
  envycli logcat --package com.x   stream logcat terfilter + berwarna
  envycli shell "pm list packages" jalankan perintah shell serentak
  envycli pull /sdcard/file .      tarik file dari semua device
  envycli push local.txt /sdcard/  kirim file ke semua device
  envycli db migrate               jalankan migrasi PostgreSQL
  envycli history                  lihat riwayat run`,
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
