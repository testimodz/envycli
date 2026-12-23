# Envy CLI Tool

**Multi-Device ADB Automation & Logcat Streamer CLI** — atur banyak HP Android sekaligus lewat USB/Wi-Fi ADB dari satu terminal. Ditulis dengan Go + PostgreSQL.

## Fitur

- **Auto-detect device** (`envy devices`) — parsing `adb devices -l`, tandai USB vs Wi-Fi ADB, metadata via `getprop` (`--long`), simpan inventory ke PostgreSQL (`--save`).
- **Install APK paralel** (`envy install app.apk`) — pasang ke semua device online sekaligus dengan worker pool, ringkasan OK/FAILED per device, exit code non-zero bila ada yang gagal.
- **Logcat streamer** (`envy logcat --package com.app`) — filter per package (PID dari `pidof` + fallback `ps -A`, dipoll ulang tiap 2 detik untuk mengikuti restart) atau per PID, warna level log (V/D/I/W/E/F), prefix serial saat multi-device.
- **Shell serentak** (`envy shell "pm list packages -3"`) — jalankan perintah shell ke semua device paralel.
- **Transfer file + progress bar** (`envy pull` / `envy push`) — tarik file/library per device ke `<out>/<serial>/`, kirim file ke semua device. Progress bar live per device (nama file, bar, persen, ukuran byte) via `adb -p`, fallback aman jika adb lama tidak dukung `-p`.
- **Riwayat di PostgreSQL** — setiap run (install/shell/pull/push) dan sesi logcat tercatat; lihat dengan `envy history` / `envy history --id N`.
- **Wi-Fi ADB** — `envy connect <ip:port>` / `envy disconnect [ip:port]` / `envy wifi <serial>` (otomatis `tcpip` + `connect` pakai IP device).
- **Kelola device** — `envy info` (model, Android, SDK, layar, baterai, storage, IP, serial HW), `envy reboot [--bootloader|--recovery]`, `envy doctor` (cek adb, PostgreSQL, unauthorized, USB permission), `envy wait -n N` (tunggu N device online), `envy watch` (pantau hot-plug).
- **Kelola aplikasi** — `envy uninstall|launch|stop|clear <package>` paralel, `envy apps [--third-party] [--diff]` (tabel package × device, highlight versi beda dengan `*`), `envy install --apks-dir <dir>` dan `--split` (`install-multiple`).
- **Capture & debug** — `envy screencap` (PNG per device), `envy record --seconds N` (screenrecord + pull), `envy bugreport`, `envy dumpsys <service>`, `envy logcat --grep/--exclude/--crash/--pid/--to-file`.
- **Scenario runner** — `envy run scenario.yaml`: langkah `install → clear → launch → wait → shell → screencap → pull → push → uninstall → stop` dijalankan berurutan, paralel per device; hasil tercatat di `runs` + `scenario_steps`.
- **Report & history** — `envy report --format csv|json|html` (filter `--kind`, `--since`, `--limit`), `envy history --kind ... --since 7d`, `envy history --id N` (termasuk detail langkah scenario), `envy devices --saved` (inventory dari DB tanpa adb).

## Prasyarat

- **PostgreSQL** aktif (lokal atau server) beserta database & user yang sudah dibuat.
- **Go 1.22+** *(hanya diperlukan jika build dari source)*.

Backend ADB (pilih salah satu):

| Backend | Keterangan |
|---------|------------|
| `binary` (default) | Memanggil binary `adb` (harus terpasang di PATH, atau set `--adb <path>` / env `ADB`). |
| `direct` | Protokol ADB murni di Go — **tidak perlu install `adb`**. Aktifkan dengan `--adb direct` atau otomatis jika `adb` tidak ditemukan di PATH. |

```bash
# Otomatis: pakai direct jika adb tidak ada, binary jika ada
./bin/envy devices

# Paksa direct mode
./bin/envy --adb direct devices

# Paksa binary mode
./bin/envy --adb /usr/bin/adb devices

# Pairing wireless debugging (hanya direct mode)
./bin/envy --adb direct pair 192.168.1.20:43212 123456
./bin/envy --adb direct connect 192.168.1.20:5555
```

Kunci ADB otomatis dimuat dari `~/.android/adbkey`.

## Instalasi

### 1. Dari GitHub Releases (Direkomendasikan — Linux x86_64)

Unduh binary `envy` dari halaman [Releases](https://github.com/testimodz/envycli/releases/latest), lalu pasang ke `PATH`:

```bash
curl -L -o ~/.local/bin/envy \
  [https://github.com/testimodz/envycli/releases/latest/download/envy](https://github.com/testimodz/envycli/releases/latest/download/envy)
chmod +x ~/.local/bin/envy
```

*(Pastikan `~/.local/bin` sudah ada di `$PATH` kamu.)*

### 2. Build dari source

```bash
go mod tidy
make build          # menghasilkan bin/envy
```

*(Untuk memastikan binary bisa jalan di distro Linux x86_64 lain tanpa isu versi `glibc`, kamu juga bisa build statis: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/envy .`)*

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

# Database & Riwayat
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
cmd/                 perintah cobra (devices, install, logcat, shell, pull/push, db, history)
internal/adb/        wrapper binary adb (devices, install, app lifecycle, capture, logcat stream, pidof)
internal/scenario/   loader YAML + runner scenario multi-device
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
- `scenario_steps` — detail hasil tiap langkah scenario per device