// Package config membaca konfigurasi Envy CLI Tool dari environment.
package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// Config menyimpan seluruh pengaturan runtime.
type Config struct {
	DatabaseURL string
	ADBPath     string
	Concurrency int
	Color       string // auto | always | never
	Progress    string // auto | never
}

// Load membaca konfigurasi: env > file .env di working dir / home > default.
func Load() Config {
	loadDotEnv(".env")
	if home, err := os.UserHomeDir(); err == nil {
		loadDotEnv(filepath.Join(home, ".envy.env"))
	}
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		ADBPath:     os.Getenv("ADB"),
		Concurrency: 8,
		Color:       os.Getenv("ENVY_COLOR"),
		Progress:    os.Getenv("ENVY_PROGRESS"),
	}
	if cfg.Progress == "" {
		cfg.Progress = "auto"
	}
	if cfg.Color == "" {
		cfg.Color = "auto"
	}
	return cfg
}

// loadDotEnv memuat KEY=VALUE sederhana tanpa menimpa env yang sudah ada.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
}
