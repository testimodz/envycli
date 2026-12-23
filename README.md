# Envy CLI Tool

**Multi-Device ADB Automation & Logcat Streamer CLI** — atur banyak HP Android sekaligus lewat USB/Wi-Fi ADB dari satu terminal. Ditulis dengan Go + PostgreSQL.

## Fitur

- **Auto-detect device** (`envy devices`) — parsing `adb devices -l`, tandai USB vs Wi-Fi ADB, metadata via `getprop` (`--long`), simpan inventory ke PostgreSQL (`--save`).
- **Install APK paralel** (`envy install app.apk`) — pasang ke semua device online sekaligus dengan worker pool, ringkasan OK/FAILED per device, exit code non-zero bila ada yang gagal.
- **Logcat streamer** (`envy logcat --package com.app`) — filter per package (PID dari `pidof` + fallback `ps -A`, dipoll ulang tiap 2 detik untuk mengikuti restart) atau per PID, warna level log (V/D/I/W/E/F), prefix serial saat multi-device.
- **Shell serentak** (`envy shell "pm list packages -3"`) — jalankan perintah shell ke semua device paralel.
- **Transfer file + progress bar** (`envy pull` / `envy push`) — tarik file/library per device ke `<out>/<serial>/`, kirim file ke semua device. Progress bar live per device (nama file, bar, persen, ukuran byte) via `adb -p`, fallback aman jika adb lama tidak dukung `-p`.
- **Riwayat di PostgreSQL** — setiap run (install/shell/pull/push) dan sesi logcat tercatat; lihat dengan `envy history` / `envy history --id N`.
- **Wi-Fi ADB** — `envy connect <ip:port>` / `envy disconnect [ip:port]`.

## Instalasi

Prasyarat: Go 1.22+, binary `adb` di PATH (atau set `ADB`), PostgreSQL.

```bash
go mod tidy
make build          # menghasilkan bin/envy
cp .env.example .env  # isi DATABASE_URL
./bin/envy db migrate
```

## Penggunaan

```bash
# Deteksi device
envy devices
envy devices --long --save

# Install APK ke semua device (opsi: -r replace, -d downgrade, -g grant, -t test)
envy install app.apk --device R58M123ABC --device 192.168.1.20:5555
envy install a.apk b.apk --workers 4

# Stream logcat (Ctrl+C untuk berhenti, sesi disimpan ke DB)
envy logcat --package com.whatsapp
envy logcat --package com.whatsapp --level E --no-serial
envy logcat --device R58M123ABC

# Shell serentak
envy shell "pm list packages -3"
envy shell getprop ro.build.version.release

# Pull / Push
envy pull /sdcard/Download/laporan.pdf ./library   # progress bar live
envy push ./config.json /sdcard/Download/            # progress bar live
envy pull /sdcard/Download/app.apk --no-progress     # tanpa progress bar

# Wi-Fi ADB
envy connect 192.168.1.20:5555
envy disconnect 192.168.1.20:5555

# Database
envy db migrate
envy db status
envy history
envy history --id 3
```

### Global flags

| Flag | Keterangan |
|------|------------|
| `--db <dsn>` | Override `DATABASE_URL` |
| `--adb <path>` | Override path binary adb |
| `-w, --workers N` | Batas job paralel (default 8) |
| `--json` | Output JSON |
| `--color auto\|always\|never` | Mode warna |

Progress bar aktif otomatis saat stdout adalah terminal (TTY); non-TTY / `--json` / `--no-progress` mencetak satu baris ringkas per device (`SERIAL nama_file OK`). Set `ENVY_PROGRESS=never` untuk mematikan global.

## Struktur

```
cmd/                 perintah cobra (devices, install, logcat, shell, pull/push, db, history)
internal/adb/        wrapper binary adb (devices, install, shell, pull, push, logcat stream, pidof)
internal/device/     resolusi target device + getprop
internal/logcat/     parser threadtime, filter PID/package/level, pewarnaan
internal/run/        worker pool paralel + ringkasan
internal/shell/      eksekusi shell serentak
internal/store/      repository PostgreSQL (devices, runs, run_results, command_history, logcat_sessions)
internal/db/         koneksi pgxpool + runner migrasi
migrations/          SQL migrasi (embed ke binary)
```

## Skema database

- `devices` — inventory device (serial unik, model, versi Android, koneksi, online)
- `runs` + `run_results` — riwayat eksekusi paralel per device
- `command_history` — riwayat perintah shell
- `logcat_sessions` — statistik sesi logcat (serial, package, pids, lines, filtered)
