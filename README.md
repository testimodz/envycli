# Envy CLI Tool

**Multi-Device ADB Automation & Logcat Streamer CLI** — atur banyak HP Android sekaligus lewat USB/Wi-Fi ADB dari satu terminal. Ditulis dengan Go + PostgreSQL.

## ✅ Checklist Fitur

| Fitur | Command | Status |
|-------|---------|--------|
| Deteksi semua device (USB & Wi-Fi) | `envy devices` | ✅ |
| Metadata lengkap via getprop | `envy devices --long` | ✅ |
| Simpan inventory ke PostgreSQL | `envy devices --save` | ✅ |
| Lihat inventory dari DB (tanpa adb) | `envy devices --saved` | ✅ |
| Install APK paralel ke semua device | `envy install app.apk` | ✅ |
| Install banyak APK sekaligus | `envy install a.apk b.apk` | ✅ |
| Install semua .apk di direktori | `envy install --apks-dir ./apks` | ✅ |
| Install split APK (install-multiple) | `envy install --split` | ✅ |
| Opsi install: -r, -d, -g, -t | `envy install -r -d -g -t` | ✅ |
| Batasi device | `--device SERIAL` (boleh diulang) | ✅ |
| Uninstall package paralel | `envy uninstall com.app` | ✅ |
| Launch aplikasi | `envy launch com.app` | ✅ |
| Paksa berhenti aplikasi | `envy stop com.app` | ✅ |
| Hapus data aplikasi | `envy clear com.app` | ✅ |
| Daftar package + bandingkan versi | `envy apps [--diff] [--third-party]` | ✅ |
| Stream logcat multi-device | `envy logcat` | ✅ |
| Filter per package | `envy logcat --package com.app` | ✅ |
| Filter manual PID | `envy logcat --pid 1234` | ✅ |
| Filter level minimum | `envy logcat --level E` | ✅ |
| Filter regex (include/exclude) | `envy logcat --grep / --exclude` | ✅ |
| Hanya crash/stacktrace | `envy logcat --crash` | ✅ |
| Simpan logcat ke file | `envy logcat --to-file log.txt` | ✅ |
| Shell serentak ke semua device | `envy shell "pm list packages"` | ✅ |
| Tarik file dari semua device | `envy pull /sdcard/file ./out` | ✅ |
| Progress bar live pull/push | otomatis di TTY | ✅ |
| Kirim file ke semua device | `envy push ./file /sdcard/` | ✅ |
| Screenshot semua device | `envy screencap` | ✅ |
| Rekam layar semua device | `envy record --seconds 10` | ✅ |
| Ambil bugreport semua device | `envy bugreport` | ✅ |
| Jalankan dumpsys serentak | `envy dumpsys battery` | ✅ |
| Reboot device | `envy reboot [--bootloader|--recovery]` | ✅ |
| Aktifkan ADB Wi-Fi otomatis | `envy wifi <serial>` | ✅ |
| Sambungkan device Wi-Fi | `envy connect <ip:port>` | ✅ |
| Putuskan device Wi-Fi | `envy disconnect [ip:port]` | ✅ |
| Tunggu N device online | `envy wait -n 2` | ✅ |
| Pantau hot-plug device | `envy watch` | ✅ |
| Cek kesehatan setup | `envy doctor` | ✅ |
| Jalankan scenario YAML | `envy run scenario.yaml` | ✅ |
| Export riwayat run (CSV/JSON/HTML) | `envy report --format csv|json|html` | ✅ |
| Lihat riwayat run | `envy history [--kind --since --id]` | ✅ |
| Detail langkah scenario | `envy history --id N` | ✅ |
| Migrasi PostgreSQL | `envy db migrate` | ✅ |
| Status DB + inventory | `envy db status` | ✅ |

## Prasyarat

- Binary `adb` di `PATH` (atau set env `ADB` / flag `--adb`).
- **PostgreSQL** aktif (lokal atau server) beserta database & user yang sudah dibuat.
- **Go 1.22+** *(hanya diperlukan jika build dari source)*.

## Instalasi

### 1. Dari GitHub Releases (Direkomendasikan — Linux x86_64)

Unduh binary `envy` dari halaman [Releases](https://github.com/testimodz/envycli/releases/latest), lalu pasang ke `PATH`:

```bash
curl -L -o ~/.local/bin/envy \
  https://github.com/testimodz/envycli/releases/latest/download/envy
chmod +x ~/.local/bin/envy
```

*(Pastikan `~/.local/bin` sudah ada di `$PATH` kamu.)*

### 2. Build dari source

```bash
go mod tidy
go build -o bin/envy .
```

*(Untuk memastikan binary bisa jalan di distro Linux x86_64 lain tanpa isu versi `glibc`, gunakan: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/envy .`)*

## Konfigurasi Database

Setiap pengguna/mesin wajib mengatur koneksi PostgreSQL sendiri (binary tidak membawa server DB maupun kredensial).

1. Buat database di PostgreSQL (contoh nama: `envy`).
2. Atur `DATABASE_URL` di file `.env` (salin dari `.env.example`), di `~/.envy.env`, atau lewat flag `--db`:
   ```env
   DATABASE_URL=postgres://user:password@localhost:5432/envy?sslmode=disable
   ```
3. Jalankan migrasi dan cek koneksi:
   ```bash
   envy db migrate
   envy db status
   ```

File `.env` dibaca dari folder tempat `envy` dijalankan. File `~/.envy.env` juga dibaca otomatis sebagai fallback global.

## Penggunaan

```bash
# --- Deteksi device ---
envy devices
envy devices --long --save
envy devices --saved          # lihat inventory dari PostgreSQL (tanpa adb)

# --- Install APK ---
envy install app.apk
envy install app.apk --device R58M123ABC --device 192.168.1.20:5555
envy install a.apk b.apk --workers 4
envy install --apks-dir ./apks        # semua .apk di folder
envy install base.apk config.apk --split   # install-multiple
envy install app.apk -r -d -g -t      # replace, downgrade, grant, test

# --- Kelola aplikasi ---
envy uninstall com.example.app
envy launch com.example.app
envy stop com.example.app
envy clear com.example.app
envy apps                       # daftar package × device
envy apps --third-party         # hanya package pihak ketiga
envy apps --diff                # hanya paket dengan versi berbeda

# --- Logcat (Ctrl+C untuk berhenti, sesi disimpan ke DB) ---
envy logcat --package com.whatsapp
envy logcat --package com.whatsapp --level E --no-serial
envy logcat --device R58M123ABC
envy logcat --pid 4321 --level E
envy logcat --grep "Exception" --exclude "noise" --crash
envy logcat --to-file /tmp/logcat.txt

# --- Shell serentak ---
envy shell "pm list packages -3"
envy shell getprop ro.build.version.release
envy shell "dumpsys battery | grep level"

# --- Pull / Push (progress bar live di terminal) ---
envy pull /sdcard/Download/laporan.pdf ./library
envy push ./config.json /sdcard/Download/
envy pull /sdcard/Download/app.apk --no-progress   # tanpa progress bar

# --- Capture & debug ---
envy screencap -o screenshots
envy record --seconds 10 -o recordings
envy bugreport -o bugreports
envy dumpsys battery

# --- Wi-Fi ADB ---
envy connect 192.168.1.20:5555
envy disconnect 192.168.1.20:5555
envy wifi R58M123ABC          # tcpip 5555 + connect otomatis ke IP device

# --- Device ops ---
envy info                     # detail lengkap semua device
envy doctor                   # cek adb, DB, device unauthorized
envy wait -n 2 --timeout 60s  # tunggu 2 device online
envy watch                    # pantau hot-plug (Ctrl+C untuk berhenti)
envy reboot --device R58M123ABC

# --- Scenario otomatis ---
envy run examples/scenario.yaml
envy run smoke.yaml --device R58M123ABC -o out/

# --- Database & Riwayat ---
envy db migrate
envy db status
envy history
envy history --kind scenario --since 7d
envy history --id 3
envy report --format html --since 7d --out report.html
envy report --format csv --kind install
```

### Global flags

| Flag | Keterangan |
|------|------------|
| `--db <dsn>` | Override `DATABASE_URL` |
| `--adb <path>` | Override path binary `adb` |
| `-w, --workers N` | Batas job paralel (default 8) |
| `--json` | Output JSON |
| `--color auto\|always\|never` | Mode warna |

### Environment Variables

| Variable | Keterangan |
|----------|------------|
| `DATABASE_URL` | DSN koneksi PostgreSQL |
| `ADB` | Path ke binary `adb` |
| `ENVY_COLOR` | Mode warna (`auto`, `always`, `never`) |
| `ENVY_PROGRESS` | Set `never` untuk mematikan progress bar secara global |

Progress bar aktif otomatis saat stdout adalah terminal (TTY); non-TTY / `--json` / `--no-progress` mencetak satu baris ringkas per device (`SERIAL nama_file OK`).

## Struktur

```text
cmd/                 perintah cobra (devices, install, logcat, shell, pull/push,
                     apps, deviceops, scenario, report, db, history)
internal/adb/        wrapper binary adb (semua operasi ADB)
internal/scenario/   loader YAML + runner scenario multi-device
internal/device/     resolusi target device + getprop
internal/logcat/     parser threadtime, filter PID/package/level, pewarnaan
internal/run/        worker pool paralel + ringkasan
internal/shell/      eksekusi shell serentak
internal/store/      repository PostgreSQL (devices, runs, run_results,
                     command_history, logcat_sessions, scenario_steps)
internal/db/         koneksi pgxpool + runner migrasi
internal/progress/   progress bar live multi-device
internal/output/     pewarnaan ANSI + tabel ASCII
migrations/          SQL migrasi (embed ke binary)
```

## Skema database

- `devices` — inventory device (serial unik, model, versi Android, koneksi, online)
- `runs` + `run_results` — riwayat eksekusi paralel per device
- `command_history` — riwayat perintah shell
- `logcat_sessions` — statistik sesi logcat (serial, package, pids, lines, filtered)
- `scenario_steps` — detail hasil tiap langkah scenario per device