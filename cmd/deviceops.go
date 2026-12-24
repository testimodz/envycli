package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/adb"
	"github.com/testimodz/envy/internal/device"
	"github.com/testimodz/envy/internal/output"
)

// deviceDetail adalah metadata lengkap satu device untuk `envy info`.
type deviceDetail struct {
	device.Info
	IP         string       `json:"ip,omitempty"`
	Resolution string       `json:"resolution,omitempty"`
	Battery    *adb.Battery `json:"battery,omitempty"`
	Storage    *adb.Storage `json:"storage,omitempty"`
	Hardware   string       `json:"hardware_serial,omitempty"`
}

var (
	flagInfoDevices []string
)

var infoCmd = &cobra.Command{
	Use:   "info [serial...]",
	Short: "Detail lengkap device: model, Android, SDK, layar, baterai, storage, IP, serial hardware",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		filter := append([]string{}, flagInfoDevices...)
		filter = append(filter, args...)
		targets, err := resolveTargets(ctx, c, filter)
		if err != nil {
			return err
		}

		details := make([]deviceDetail, 0, len(targets))
		for _, d := range targets {
			in := device.Describe(ctx, c, d)
			det := deviceDetail{Info: in}
			det.IP = c.IPAddr(ctx, d.Serial)
			if out, err := c.Shell(ctx, d.Serial, "wm size"); err == nil {
				det.Resolution = adb.ParseWmSize(out)
			}
			if out, err := c.Shell(ctx, d.Serial, "dumpsys battery"); err == nil {
				b := adb.ParseBattery(out)
				det.Battery = &b
			}
			if out, err := c.Shell(ctx, d.Serial, "df -k /data"); err == nil {
				st := adb.ParseDF(out)
				det.Storage = &st
			}
			if hw, err := c.GetProp(ctx, d.Serial, "ro.serialno"); err == nil {
				det.Hardware = hw
			}
			details = append(details, det)
		}

		if flagJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(details)
		}
		for _, d := range details {
			fmt.Println(output.Colorize(output.Bold+output.Cyan, "=== "+d.Serial+" ==="))
			rows := [][]string{
				{"Model", dash(d.Model)},
				{"Product", dash(d.Product)},
				{"Device", dash(d.Device)},
				{"Android", fmt.Sprintf("%s (API %s)", dash(d.AndroidVersion), dash(d.SDK))},
				{"Koneksi", d.Connection},
				{"State", d.State},
				{"IP", dash(d.IP)},
				{"Layar", dash(d.Resolution)},
			}
			if d.Hardware != "" {
				rows = append(rows, []string{"Serial HW", d.Hardware})
			}
			if d.Battery != nil {
				rows = append(rows, []string{"Baterai", fmt.Sprintf("%d%% (%s, %.1f°C)", d.Battery.Level, dash(d.Battery.Status), d.Battery.Temperature)})
			}
			if d.Storage != nil {
				used := d.Storage.Total - d.Storage.Avail
				rows = append(rows, []string{"Storage /data", fmt.Sprintf("%s terpakai / %s total (%s free)", humanBytes(used), humanBytes(d.Storage.Total), humanBytes(d.Storage.Avail))})
			}
			for _, r := range rows {
				fmt.Printf("  %-14s : %s\n", r[0], r[1])
			}
			fmt.Println()
		}
		return nil
	},
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

var (
	flagRebootDevices    []string
	flagRebootMode       string
	flagRebootBootloader bool
	flagRebootRecovery   bool
)

var rebootCmd = &cobra.Command{
	Use:   "reboot [serial...]",
	Short: "Reboot device (default system; --bootloader / --recovery / --sideload)",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		if flagRebootBootloader {
			flagRebootMode = "bootloader"
		} else if flagRebootRecovery {
			flagRebootMode = "recovery"
		}
		c := newClient()
		filter := append([]string{}, flagRebootDevices...)
		filter = append(filter, args...)
		targets, err := resolveTargets(ctx, c, filter)
		if err != nil {
			return err
		}
		mode := flagRebootMode
		switch mode {
		case "", "system":
			mode = ""
		case "bootloader", "recovery", "sideload":
		default:
			return &invalidFlagError{msg: "--mode harus system|bootloader|recovery|sideload"}
		}
		results, err := parallelAction(ctx, "reboot", "reboot "+mode, map[string]string{"mode": mode}, serialsOf(targets), false,
			func(ctx context.Context, serial string) (string, error) {
				out, err := c.Reboot(ctx, serial, mode)
				if err == nil {
					out = "rebooting " + mode
				}
				return out, err
			}, "reboot")
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

var (
	flagWifiPort    int
	flagWifiDevices []string
)

var wifiCmd = &cobra.Command{
	Use:   "wifi <serial|ip:port>",
	Short: "Aktifkan ADB Wi-Fi otomatis (adb tcpip lalu adb connect ke IP device)",
	Long: `Menjalankan adb tcpip <port> pada device USB lalu adb connect ke IP Wi-Fi device.

Jika argumen berupa ip:port, langsung adb connect (tanpa tcpip).`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		arg := args[0]

		// Argumen ip:port → langsung connect.
		if strings.Contains(arg, ":") && !strings.HasPrefix(arg, "usb") {
			out, err := c.Connect(ctx, arg)
			fmt.Print(out)
			return err
		}

		// Argumen serial USB → tcpip lalu connect.
		if flagWifiPort <= 0 || flagWifiPort > 65535 {
			return &invalidFlagError{msg: "--port harus 1..65535"}
		}
		out, err := c.Tcpip(ctx, arg, flagWifiPort)
		if err != nil {
			return fmt.Errorf("adb tcpip: %w", err)
		}
		fmt.Println(output.Colorize(output.Gray, strings.TrimSpace(out)))
		ip := c.IPAddr(ctx, arg)
		if ip == "" {
			return fmt.Errorf("tidak bisa menemukan IP Wi-Fi device %s (pastikan Wi-Fi aktif)", arg)
		}
		addr := fmt.Sprintf("%s:%d", ip, flagWifiPort)
		// Tunggu adbd di port TCP siap.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
		connOut, err := c.Connect(ctx, addr)
		if err != nil {
			return fmt.Errorf("adb connect %s: %w", addr, err)
		}
		fmt.Print(connOut)
		if strings.Contains(strings.ToLower(connOut), "connected to") {
			fmt.Printf("%s %s\n", output.Colorize(output.Green, "Wi-Fi ADB aktif:"), addr)
		} else {
			return fmt.Errorf("adb connect %s gagal: %s", addr, strings.TrimSpace(connOut))
		}
		return nil
	},
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Cek kesehatan setup: adb, PostgreSQL, device unauthorized, USB permission",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		issues := 0
		ok := func(label, msg string) { fmt.Printf("%s %-18s %s\n", output.Colorize(output.Green, "✓"), label, msg) }
		warn := func(label, msg string) {
			issues++
			fmt.Printf("%s %-18s %s\n", output.Colorize(output.Yellow, "!"), label, msg)
		}
		bad := func(label, msg string) {
			issues++
			fmt.Printf("%s %-18s %s\n", output.Colorize(output.Red, "✗"), label, msg)
		}

		// adb
		if ver, err := c.Version(ctx); err != nil {
			bad("adb", err.Error())
		} else {
			ok("adb", ver)
		}

		// PostgreSQL
		if getConfig().DatabaseURL == "" {
			warn("postgresql", "DATABASE_URL belum di-set (riwayat & inventory tidak tersimpan)")
		} else if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error { return nil }); err != nil {
			bad("postgresql", err.Error())
		} else {
			ok("postgresql", "koneksi OK, migrasi up-to-date")
		}

		// devices
		devs, err := c.Devices(ctx)
		if err != nil {
			bad("devices", err.Error())
		} else {
			online, unauthorized, offline, noPerm := 0, 0, 0, 0
			for _, d := range devs {
				switch d.State {
				case "device":
					online++
				case "unauthorized":
					unauthorized++
				case "offline":
					offline++
				case "no permissions":
					noPerm++
				}
			}
			if len(devs) == 0 {
				warn("devices", "tidak ada device terdeteksi (USB debugging aktif?)")
			} else if online > 0 {
				ok("devices", fmt.Sprintf("%d online, %d unauthorized, %d offline, %d no-permission", online, unauthorized, offline, noPerm))
			} else {
				bad("devices", fmt.Sprintf("0 online (%d unauthorized, %d offline, %d no-permission)", unauthorized, offline, noPerm))
			}
			if unauthorized > 0 {
				warn("unauthorized", fmt.Sprintf("%d device menunggu "+
					"\"Allow USB debugging\" di layar HP", unauthorized))
			}
			if noPerm > 0 {
				warn("usb permission", fmt.Sprintf("%d device no-permission — tambahkan udev rules / jalankan sebagai user di grup plugdev", noPerm))
			}
		}

		if issues == 0 {
			fmt.Printf("\n%s\n", output.Colorize(output.Green, "Semua pemeriksaan lolos."))
		} else {
			fmt.Printf("\n%s %d hal perlu diperhatikan.\n", output.Colorize(output.Yellow, "Perhatian:"), issues)
			os.Exit(1)
		}
		return nil
	},
}

var (
	flagWaitCount   int
	flagWaitTimeout time.Duration
)

var waitCmd = &cobra.Command{
	Use:   "wait",
	Short: "Tunggu sampai N device online (default 1) — berguna sebelum mulai test di CI",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		if flagWaitCount <= 0 {
			flagWaitCount = 1
		}
		c := newClient()
		start := time.Now()
		deadline := start.Add(flagWaitTimeout)
		lastCount := -1
		for {
			devs, err := c.Devices(ctx)
			if err == nil {
				online := 0
				for _, d := range devs {
					if d.Online() {
						online++
					}
				}
				if online != lastCount {
					lastCount = online
					fmt.Printf("[%s] device online: %d/%d\n", time.Since(start).Round(time.Millisecond), online, flagWaitCount)
				}
				if online >= flagWaitCount {
					fmt.Printf("%s %d device siap setelah %s\n", output.Colorize(output.Green, "OK"), online, time.Since(start).Round(time.Millisecond))
					return nil
				}
			}
			if flagWaitTimeout > 0 && time.Now().After(deadline) {
				return fmt.Errorf("timeout menunggu %d device online (hanya %d online)", flagWaitCount, maxInt(lastCount, 0))
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(1 * time.Second):
			}
		}
	},
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Pantau hot-plug device secara live (muncul/putus)",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		prev := map[string]string{}
		fmt.Println(output.Colorize(output.Gray, "Memantau perubahan device... (Ctrl+C untuk berhenti)"))
		for {
			devs, err := c.Devices(ctx)
			if err == nil {
				cur := map[string]string{}
				for _, d := range devs {
					cur[d.Serial] = d.State
				}
				ts := time.Now().Format("15:04:05")
				for serial, state := range cur {
					if old, ok := prev[serial]; !ok {
						fmt.Printf("%s %s %s (%s)\n", output.Colorize(output.Gray, ts), output.Colorize(output.Green, "+ terhubung"), serial, state)
					} else if old != state {
						fmt.Printf("%s %s %s (%s -> %s)\n", output.Colorize(output.Gray, ts), output.Colorize(output.Yellow, "~ berubah  "), serial, old, state)
					}
				}
				for serial, state := range prev {
					if _, ok := cur[serial]; !ok {
						fmt.Printf("%s %s %s (sebelumnya %s)\n", output.Colorize(output.Gray, ts), output.Colorize(output.Red, "- terputus "), serial, state)
					}
				}
				prev = cur
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(1 * time.Second):
			}
		}
	},
}

var (
	flagScreencapDevices []string
	flagScreencapOut     string
)

var screencapCmd = &cobra.Command{
	Use:   "screencap",
	Short: "Ambil screenshot semua device secara paralel ke <out>/<serial>_<timestamp>.png",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, flagScreencapDevices)
		if err != nil {
			return err
		}
		outDir := flagScreencapOut
		if outDir == "" {
			outDir = "screenshots"
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		stamp := time.Now().Format("20060102_150405")
		results, err := parallelAction(ctx, "screencap", outDir, nil, serialsOf(targets), false,
			func(ctx context.Context, serial string) (string, error) {
				path := fmt.Sprintf("%s/%s_%s.png", outDir, sanitizeFilename(serial), stamp)
				n, err := c.Screencap(ctx, serial, path)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("%s (%s)", path, humanBytes(n)), nil
			}, "screencap")
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

func sanitizeFilename(s string) string {
	r := strings.NewReplacer(":", "_", "/", "_", " ", "_")
	return r.Replace(s)
}

var (
	flagRecordDevices []string
	flagRecordSeconds int
	flagRecordOut     string
	flagRecordNoSave  bool
)

var recordCmd = &cobra.Command{
	Use:   "record",
	Short: "Rekam layar semua device paralel lalu tarik hasilnya (screenrecord)",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, flagRecordDevices)
		if err != nil {
			return err
		}
		if flagRecordSeconds <= 0 || flagRecordSeconds > 180 {
			return &invalidFlagError{msg: "--seconds harus 1..180"}
		}
		outDir := flagRecordOut
		if outDir == "" {
			outDir = "recordings"
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		stamp := time.Now().Format("20060102_150405")
		results, err := parallelAction(ctx, "record", "record", map[string]any{"seconds": flagRecordSeconds}, serialsOf(targets), flagRecordNoSave,
			func(ctx context.Context, serial string) (string, error) {
				remote := "/data/local/tmp/envy_record.mp4"
				if _, err := c.ScreenRecord(ctx, serial, remote, flagRecordSeconds); err != nil {
					return "", err
				}
				dest := fmt.Sprintf("%s/%s_%s.mp4", outDir, sanitizeFilename(serial), stamp)
				if _, err := c.Pull(ctx, serial, remote, dest); err != nil {
					return "", fmt.Errorf("rekam OK tapi pull gagal: %w", err)
				}
				_, _ = c.Shell(ctx, serial, "rm -f "+remote)
				return dest, nil
			}, "screenrecord "+strconv.Itoa(flagRecordSeconds)+"s")
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

var (
	flagBugreportDevices []string
	flagBugreportOut     string
)

var bugreportCmd = &cobra.Command{
	Use:   "bugreport",
	Short: "Ambil bugreport dari semua device secara paralel",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, flagBugreportDevices)
		if err != nil {
			return err
		}
		outDir := flagBugreportOut
		if outDir == "" {
			outDir = "bugreports"
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		results, err := parallelAction(ctx, "bugreport", outDir, nil, serialsOf(targets), false,
			func(ctx context.Context, serial string) (string, error) {
				dest := fmt.Sprintf("%s/%s", outDir, sanitizeFilename(serial))
				if err := os.MkdirAll(dest, 0o755); err != nil {
					return "", err
				}
				out, err := c.Bugreport(ctx, serial, dest, nil)
				if err != nil {
					return out, err
				}
				return dest, nil
			}, "bugreport")
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

var (
	flagDumpsysDevices []string
	flagDumpsysNoSave  bool
)

var dumpsysCmd = &cobra.Command{
	Use:   "dumpsys <service>",
	Short: "Jalankan dumpsys <service> serentak ke semua device",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, flagDumpsysDevices)
		if err != nil {
			return err
		}
		service := args[0]
		results, err := parallelAction(ctx, "dumpsys", service, nil, serialsOf(targets), flagDumpsysNoSave,
			func(ctx context.Context, serial string) (string, error) {
				return c.Shell(ctx, serial, "dumpsys "+service)
			}, "dumpsys "+service)
		if err != nil {
			return err
		}
		if !flagJSON {
			// Output lengkap (tabel hanya menampilkan baris pertama, jadi tampilkan mentah juga).
			for _, r := range results {
				fmt.Printf("\n%s\n", output.Colorize(output.Bold+output.Cyan, "=== "+r.Serial+" ==="))
				fmt.Print(r.Output)
			}
		}
		exitIfFailed(results)
		return nil
	},
}

func init() {
	infoCmd.Flags().StringSliceVarP(&flagInfoDevices, "device", "d", nil, "batasi ke serial device tertentu")
	rebootCmd.Flags().StringSliceVarP(&flagRebootDevices, "device", "d", nil, "batasi ke serial device tertentu")
	rebootCmd.Flags().StringVar(&flagRebootMode, "mode", "system", "mode reboot: system|bootloader|recovery|sideload")
	rebootCmd.Flags().BoolVar(&flagRebootBootloader, "bootloader", false, "shortcut untuk --mode bootloader")
	rebootCmd.Flags().BoolVar(&flagRebootRecovery, "recovery", false, "shortcut untuk --mode recovery")
	wifiCmd.Flags().IntVarP(&flagWifiPort, "port", "p", 5555, "port TCP ADB")
	wifiCmd.Flags().StringSliceVarP(&flagWifiDevices, "device", "d", nil, "batasi ke serial device tertentu")
	waitCmd.Flags().IntVarP(&flagWaitCount, "count", "n", 1, "jumlah device online yang ditunggu")
	waitCmd.Flags().DurationVar(&flagWaitTimeout, "timeout", 0, "batas waktu tunggu (0 = tanpa batas)")
	screencapCmd.Flags().StringSliceVarP(&flagScreencapDevices, "device", "d", nil, "batasi ke serial device tertentu")
	screencapCmd.Flags().StringVarP(&flagScreencapOut, "out", "o", "screenshots", "direktori output")
	recordCmd.Flags().StringSliceVarP(&flagRecordDevices, "device", "d", nil, "batasi ke serial device tertentu")
	recordCmd.Flags().IntVar(&flagRecordSeconds, "seconds", 10, "durasi rekam (detik)")
	recordCmd.Flags().StringVarP(&flagRecordOut, "out", "o", "recordings", "direktori output")
	recordCmd.Flags().BoolVar(&flagRecordNoSave, "no-save", false, "jangan catat run ke PostgreSQL")
	bugreportCmd.Flags().StringSliceVarP(&flagBugreportDevices, "device", "d", nil, "batasi ke serial device tertentu")
	bugreportCmd.Flags().StringVarP(&flagBugreportOut, "out", "o", "bugreports", "direktori output")
	dumpsysCmd.Flags().StringSliceVarP(&flagDumpsysDevices, "device", "d", nil, "batasi ke serial device tertentu")
	dumpsysCmd.Flags().BoolVar(&flagDumpsysNoSave, "no-save", false, "jangan catat run ke PostgreSQL")
	rootCmd.AddCommand(infoCmd, rebootCmd, wifiCmd, doctorCmd, waitCmd, watchCmd, screencapCmd, recordCmd, bugreportCmd, dumpsysCmd)
}
