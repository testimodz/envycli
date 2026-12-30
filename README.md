# Envy CLI Tool

**Multi-Device ADB Automation & Logcat Streamer CLI** — atur banyak HP Android sekaligus lewat USB/Wi-Fi ADB dari satu terminal. Ditulis dengan Go.

## ✅ Checklist Fitur

| Fitur | Command | Status |
|-------|---------|--------|
| Deteksi semua device (USB & Wi-Fi) | `envy devices [--long]` | ✅ |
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
| Atur izin runtime aplikasi | `envy perm <grant\|revoke\|list>` | ✅ |
| Kirim input event (tap, swipe, text, key) | `envy input <action> [args...]` | ✅ |
| Buka URL / deep link | `envy open <url>` | ✅ |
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
| Reboot device | `envy reboot [--bootloader\|--recovery\|--mode]` | ✅ |
| Aktifkan ADB Wi-Fi otomatis | `envy wifi <serial>` | ✅ |
| Sambungkan device Wi-Fi | `envy connect <ip:port>` | ✅ |
| Putuskan device Wi-Fi | `envy disconnect [ip:port]` | ✅ |
| Tunggu N device online | `envy wait -n 2` | ✅ |
| Pantau hot-plug device | `envy watch` | ✅ |
| Cek kesehatan setup | `envy doctor` | ✅ |
| Detail lengkap device | `envy info` | ✅ |
| Jalankan scenario YAML | `envy run scenario.yaml` | ✅ |

> Checklist berisi 39 baris fitur aktif; semua command di `envy --help` tercakup. Dependensi eksternal: hanya binary `adb`.

## Prasyarat

- Binary `adb` di `PATH` (atau set env `ADB` / flag `--adb`).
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

## Penggunaan

> Semua perintah paralel mendukung `--device/-d SERIAL` (boleh diulang) dan `--workers/-w N`.
> Output JSON global: `--json`.

### `envy devices`

```bash
envy devices                  # tabel SERIAL / MODEL / CONN / STATE
envy devices --long           # + metadata getprop (model, versi Android, SDK)
envy devices --json           # output JSON
```

### `envy install`

```bash
envy install app.apk
envy install app.apk --device R58M123ABC --device 192.168.1.20:5555
envy install a.apk b.apk --workers 4
envy install --apks-dir ./apks              # semua .apk di folder (urut nama)
envy install base.apk config.apk --split    # install-multiple
envy install app.apk -r -d -g -t            # replace (default true), downgrade, grant, test
```

### Kelola aplikasi

```bash
envy uninstall com.example.app
envy launch com.example.app
envy stop com.example.app
envy clear com.example.app
envy apps                       # package × device
envy apps --third-party         # hanya package third-party (-3)
envy apps --diff                # hanya package yang versinya beda antar device
envy perm grant com.example.app android.permission.CAMERA
envy perm revoke com.example.app android.permission.RECORD_AUDIO
envy perm list com.example.app
envy perm list                  # semua permission
envy input tap 500 1000
envy input swipe 100 100 500 500
envy input text "halo dunia"
envy input key 3                # kode keyevent (3 = HOME)
envy open https://example.com
envy open myapp://screen/detail?id=123
```

### `envy logcat`

Tekan Ctrl+C untuk berhenti. Filter PID package di-poll ulang tiap 2 detik agar mengikuti app yang restart.

```bash
envy logcat --package com.whatsapp
envy logcat --package com.whatsapp --level E --no-serial
envy logcat --device R58M123ABC
envy logcat --pid 4321 --level E
envy logcat --grep "Exception" --exclude "noise" --crash
envy logcat --to-file /tmp/logcat.txt       # append, plain text tanpa ANSI
```

### `envy shell`

```bash
envy shell "pm list packages -3"
envy shell getprop ro.build.version.release
envy shell "dumpsys battery | grep level"
envy shell pm list packages -q              # -q/--quiet: hanya output device
```

### `envy pull` / `envy push`

```bash
envy pull /sdcard/Download/laporan.pdf ./library
envy pull /sdcard/Download/app.apk --no-progress   # tanpa progress bar
envy push ./config.json /sdcard/Download/
```

Progress bar aktif otomatis saat stdout TTY. Non-TTY / `--no-progress` / `--json` mencetak satu baris ringkas per device (`SERIAL nama_file OK`).
File `pull` disimpan ke `<local-dir>/<serial>/<basename>` (default `./pulled`).

### Capture & debug

```bash
envy screencap -o screenshots       # <serial>_<timestamp>.png
envy record --seconds 10 -o recordings
envy bugreport -o bugreports
envy dumpsys battery
envy info                           # model, Android, SDK, layar, baterai, storage, IP, serial HW
```

### Wi-Fi ADB

```bash
envy connect 192.168.1.20:5555
envy disconnect 192.168.1.20:5555
envy disconnect                      # putuskan semua
envy wifi R58M123ABC                 # adb tcpip 5555 + connect otomatis ke IP device
envy wifi R58M123ABC --port 5556
envy wifi 192.168.1.20:5555          # langsung connect (tanpa tcpip)
```

### Device ops

```bash
envy doctor                          # cek adb, device unauthorized, USB permission
envy wait -n 2 --timeout 60s         # tunggu 2 device online
envy watch                           # pantau hot-plug (Ctrl+C untuk berhenti)
envy reboot --device R58M123ABC
envy reboot --bootloader             # atau --recovery / --mode sideload
```

### Scenario YAML

```bash
envy run examples/scenario.yaml
envy run smoke.yaml --device R58M123ABC -o out/
```

Step yang didukung: `install`, `uninstall`, `launch`, `stop`, `clear`, `shell`, `pull`, `push`, `screencap`, `wait`.
Catatan: `install` di scenario selalu pakai `-r` (replace).

### Global flags

| Flag | Keterangan |
|------|------------|
| `--adb <path>` | Override path binary `adb` |
| `-w, --workers N` | Batas job paralel (default 8) |
| `--json` | Output JSON |
| `--color auto\|always\|never` | Mode warna |

### Environment Variables

| Variable | Keterangan |
|----------|------------|
| `ADB` | Path ke binary `adb` |
| `ENVY_COLOR` | Mode warna (`auto`, `always`, `never`) |
| `ENVY_PROGRESS` | Set `never` untuk mematikan progress bar secara global |

File `.env` dibaca dari folder tempat `envy` dijalankan. File `~/.envy.env` juga dibaca otomatis sebagai fallback global.

Progress bar aktif otomatis saat stdout adalah terminal (TTY); non-TTY / `--json` / `--no-progress` mencetak satu baris ringkas per device (`SERIAL nama_file OK`).

## Struktur

```text
cmd/                 perintah cobra (devices, install, logcat, shell, pull/push,
                     apps, deviceops, scenario, input, perm, open)
internal/adb/        wrapper binary adb (semua operasi ADB)
internal/scenario/   loader YAML + runner scenario multi-device
internal/device/     resolusi target device + getprop
internal/logcat/     parser threadtime, filter PID/package/level, pewarnaan
internal/run/        worker pool paralel + ringkasan
internal/shell/      eksekusi shell serentak
internal/config/     pembacaan konfigurasi env / .env
internal/progress/   progress bar live multi-device
internal/output/     pewarnaan ANSI + tabel ASCII
```
