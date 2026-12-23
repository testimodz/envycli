package cmd

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/db"
	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/store"
)

var connectCmd = &cobra.Command{
	Use:   "connect [ip:port]",
	Short: "Sambungkan device Android lewat Wi-Fi ADB (adb connect)",
	Long: `Sambungkan device Android lewat Wi-Fi ADB (adb connect).

Tanpa argumen, akan otomatis menyambungkan semua device Wi-Fi (tcp) yang
tercatat di inventory PostgreSQL (hasil ` + "`envy devices --save`" + `).

Contoh:
  envy connect 192.168.1.20:5555   sambungkan satu device
  envy connect                     auto-connect semua device Wi-Fi di inventory`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		if len(args) == 0 {
			// Auto-connect semua device Wi-Fi (tcp) ONLINE di inventory PostgreSQL.
			return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				devs, err := s.ListDevices(ctx, true)
				if err != nil {
					return err
				}
				type devInfo struct {
					serial string
					ip     string
				}
				tcpDevs := []devInfo{}
				for _, d := range devs {
					if d.Connection == "tcp" || strings.Contains(d.Serial, ":") {
						host, _, _ := strings.Cut(d.Serial, ":")
						if host != "" {
							tcpDevs = append(tcpDevs, devInfo{serial: d.Serial, ip: host})
						}
					}
				}
				if len(tcpDevs) == 0 {
					fmt.Println("Tidak ada device Wi-Fi (tcp) di inventory. Jalankan `envy devices --save` dulu.")
					return nil
				}
				c := newClient()
				for _, d := range tcpDevs {
					newAddr, err := c.Connect(ctx, d.serial)
					if err != nil {
						fmt.Fprintf(os.Stderr, "%s: gagal (%v)\n", d.serial, err)
						continue
					}
					if newAddr != d.serial {
						if err := s.UpdateDeviceSerial(ctx, d.serial, newAddr); err != nil {
							fmt.Fprintf(os.Stderr, "%s: gagal update port: %v\n", d.serial, err)
						}
					}
					fmt.Print(newAddr + "\n")
				}
				return nil
			})
		}

		addr := resolveAddr(ctx, args[0])
		newAddr, err := newClient().Connect(ctx, addr)
		if err != nil {
			return err
		}
		if newAddr != addr {
			if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				return s.UpdateDeviceSerial(ctx, addr, newAddr)
			}); err != nil {
				fmt.Fprintf(os.Stderr, "peringatan: gagal update port: %v\n", err)
			}
		}
		fmt.Print(newAddr + "\n")
		return nil
	},
}

var disconnectCmd = &cobra.Command{
	Use:   "disconnect [ip:port]",
	Short: "Putuskan device Wi-Fi ADB (kosong = semua)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		addr := ""
		if len(args) == 1 {
			addr = resolveAddr(ctx, args[0])
		}
		out, err := newClient().Disconnect(ctx, addr)
		fmt.Print(out)
		return err
	},
}

var dbCmd = &cobra.Command{
	Use:   "db",
	Short: "Kelola database PostgreSQL envy",
}

var dbMigrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Jalankan migrasi skema ke PostgreSQL (DATABASE_URL / --db)",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		pool, err := db.Connect(ctx, getConfig().DatabaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		applied, err := db.Migrate(ctx, pool)
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			fmt.Println("Skema sudah up-to-date.")
			return nil
		}
		for _, m := range applied {
			fmt.Println(output.Colorize(output.Green, "applied: ") + m)
		}
		return nil
	},
}

var dbStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Cek koneksi PostgreSQL dan daftar device di inventory",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			devs, err := s.ListDevices(ctx, false)
			if err != nil {
				return err
			}
			fmt.Printf("PostgreSQL: %s\n", output.Colorize(output.Green, "connected"))
			fmt.Printf("Inventory : %d device tercatat\n", len(devs))
			return nil
		})
	},
}

var (
	flagHistoryLimit int
	flagHistoryID    int64
	flagHistoryKind  string
	flagHistorySince string
	flagHistoryCmds  bool
)

var historyCmd = &cobra.Command{
	Use:   "history",
	Short: "Lihat riwayat run (install/shell/pull/push) dari PostgreSQL",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			if flagHistoryCmds {
				rows, err := s.ListCommandHistory(ctx, flagHistoryLimit)
				if err != nil {
					return err
				}
				if flagJSON {
					enc := json.NewEncoder(os.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(rows)
				}
				if len(rows) == 0 {
					fmt.Println("Belum ada riwayat perintah shell.")
					return nil
				}
				tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "ID\tPERINTAH\tSERIAL\tEXIT\tDURASI\tWAKTU")
				for _, r := range rows {
					status := output.Colorize(output.Green, "OK")
					if r.ExitCode != 0 {
						status = output.Colorize(output.Red, fmt.Sprintf("exit %d", r.ExitCode))
					}
					fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%s\n", r.ID, r.Command, r.Serial, status, r.DurationMs, r.CreatedAt.Local().Format(time.RFC3339))
				}
				return tw.Flush()
			}
			if flagHistoryID > 0 {
				// Run scenario punya detail langkah di scenario_steps.
				if steps, err := s.ListScenarioSteps(ctx, flagHistoryID); err == nil && len(steps) > 0 {
					if flagJSON {
						enc := json.NewEncoder(os.Stdout)
						enc.SetIndent("", "  ")
						return enc.Encode(steps)
					}
					rows := make([][]string, 0, len(steps))
					for _, st := range steps {
						status := output.Colorize(output.Green, "OK")
						if st.Status != "ok" {
							status = output.Colorize(output.Red, "FAILED")
						}
						detail := firstNonEmptyLine(st.Output)
						if st.Error != "" {
							detail = lastLine(st.Error)
						}
						rows = append(rows, []string{fmt.Sprintf("#%d", st.StepIndex), st.Action, st.Serial, status, fmt.Sprintf("%.1fs", float64(st.DurationMs)/1000), detail})
					}
					output.Table(os.Stdout, []string{"STEP", "ACTION", "SERIAL", "STATUS", "DURASI", "KETERANGAN"}, rows)
					return nil
				}
				results, err := s.RunDetail(ctx, flagHistoryID)
				if err != nil {
					return err
				}
				if len(results) == 0 {
					fmt.Printf("Run #%d tidak ditemukan atau belum punya hasil.\n", flagHistoryID)
					return nil
				}
				if flagJSON {
					enc := json.NewEncoder(os.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(results)
				}
				for _, r := range results {
					status := output.Colorize(output.Green, "OK")
					if !r.OK() {
						status = output.Colorize(output.Red, "FAILED")
					}
					fmt.Printf("%s %s (exit %d, %.1fs)\n", r.Serial, status, r.ExitCode, r.Duration.Seconds())
					if r.ErrorMsg != "" {
						fmt.Printf("  %s\n", r.ErrorMsg)
					}
				}
				return nil
			}

			runs, err := s.ListRunsFiltered(ctx, store.RunFilter{Limit: flagHistoryLimit, Kind: flagHistoryKind, Since: flagHistorySince})
			if err != nil {
				return err
			}
			if flagJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(runs)
			}
			if len(runs) == 0 {
				fmt.Println("Belum ada riwayat run.")
				return nil
			}
			tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tKIND\tTARGET\tSTATUS\tOK\tFAIL\tWAKTU")
			for _, r := range runs {
				status := r.Status
				switch r.Status {
				case "ok":
					status = output.Colorize(output.Green, r.Status)
				case "failed":
					status = output.Colorize(output.Red, r.Status)
				case "partial":
					status = output.Colorize(output.Yellow, r.Status)
				}
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%d\t%s\n", r.ID, r.Kind, r.Target, status, r.OK, r.Failed, r.StartedAt.Local().Format(time.RFC3339))
			}
			return tw.Flush()
		})
	},
}

func init() {
	dbCmd.AddCommand(dbMigrateCmd, dbStatusCmd)
	historyCmd.Flags().IntVarP(&flagHistoryLimit, "limit", "n", 20, "jumlah run terbaru yang ditampilkan")
	historyCmd.Flags().Int64Var(&flagHistoryID, "id", 0, "tampilkan detail hasil untuk run ID tertentu")
	historyCmd.Flags().StringVar(&flagHistoryKind, "kind", "", "filter jenis run: install|shell|pull|push|uninstall|launch|stop|clear|reboot|screencap|record|bugreport|dumpsys|scenario")
	historyCmd.Flags().StringVar(&flagHistorySince, "since", "", "filter waktu, mis. 7d, 24h, 30m, atau tanggal 2026-12-01")
	historyCmd.Flags().BoolVar(&flagHistoryCmds, "commands", false, "tampilkan riwayat perintah shell (command_history)")
	rootCmd.AddCommand(connectCmd, disconnectCmd, dbCmd, historyCmd)
}

var cleanCmd = &cobra.Command{
	Use:   "clean --older-than <durasi>",
	Short: "Bersihkan run lama dari riwayat PostgreSQL",
	Long: `Menghapus run dan hasilnya yang lebih lama dari durasi tertentu.

Contoh:
  envy clean --older-than 30d   hapus run lebih tua dari 30 hari
  envy clean --older-than 24h   hapus run lebih tua dari 24 jam`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		if flagCleanOlderThan == "" {
			return fmt.Errorf("--older-than wajib diisi (mis. 30d, 24h)")
		}
		dur, err := parseDuration(flagCleanOlderThan)
		if err != nil {
			return err
		}
		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			n, err := s.CleanOldRuns(ctx, dur)
			if err != nil {
				return err
			}
			fmt.Printf("Menghapus %d run lama.\n", n)
			return nil
		})
	},
}

var flagCleanOlderThan string

var rediscoverCmd = &cobra.Command{
	Use:   "rediscover [ip]",
	Short: "Scan ulang port ADB Wi-Fi di device yang tersimpan di inventory",
	Long: `Scan ulang port ADB Wi-Fi (5555, 5556, 5557, 5558) di device yang ada di
inventory PostgreSQL. Berguna setelah device reboot dan port ADB berubah.

Contoh:
  envy rediscover              scan semua device Wi-Fi di inventory
  envy rediscover 192.168.1.20 scan satu IP tertentu`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			devs, err := s.ListDevices(ctx, false)
			if err != nil {
				return err
			}
			ips := map[string]string{} // ip -> old serial
			for _, d := range devs {
				if d.Connection == "tcp" || strings.Contains(d.Serial, ":") {
					host, _, _ := strings.Cut(d.Serial, ":")
					if host != "" {
						ips[host] = d.Serial
					}
				}
			}
			if len(args) == 1 {
				host := args[0]
				if _, ok := ips[host]; !ok {
					fmt.Printf("%s tidak ada di inventory. Jalankan `envy devices --save` dulu.\n", host)
					return nil
				}
				ips = map[string]string{host: ips[host]}
			}
			if len(ips) == 0 {
				fmt.Println("Tidak ada device Wi-Fi di inventory. Jalankan `envy devices --save` dulu.")
				return nil
			}

			c := newClient()
			ports := []int{5555, 5556, 5557, 5558, 5559}
			found := 0
			for ip, oldSerial := range ips {
				for _, port := range ports {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					addr := net.JoinHostPort(ip, fmt.Sprint(port))
					out, err := c.Connect(ctx, addr)
					if err != nil {
						continue
					}
					fmt.Printf("%s -> %s\n", addr, out)
					if strings.Contains(out, "port berganti") {
						// Update serial di inventory ke port baru.
						if err := s.UpdateDeviceSerial(ctx, oldSerial, addr); err != nil {
							fmt.Fprintf(os.Stderr, "gagal update serial %s: %v\n", addr, err)
						}
					}
					found++
					break
				}
			}
			if found == 0 {
				fmt.Println("Tidak ada device yang merespon.")
			}
			return nil
		})
	},
}

func init() {
	rediscoverCmd.Flags().StringVar(&flagCleanOlderThan, "older-than", "", "hapus run lebih lama dari durasi ini (mis. 30d, 24h)")
	rootCmd.AddCommand(cleanCmd, rediscoverCmd)
}

// parseDuration mengubah string durasi (30d, 24h, 7d, 1h) menjadi time.Duration.
func parseDuration(s string) (time.Duration, error) {
	if len(s) < 2 {
		return 0, fmt.Errorf("durasi tidak valid: %s", s)
	}
	unit := s[len(s)-1]
	num := s[:len(s)-1]
	var d time.Duration
	switch unit {
	case 'd':
		d = 24 * time.Hour
	case 'h':
		d = time.Hour
	case 'm':
		d = time.Minute
	case 's':
		d = time.Second
	default:
		return 0, fmt.Errorf("satuan durasi tidak dikenal: %c (pakai d, h, m, s)", unit)
	}
	n, err := parseInt(num)
	if err != nil {
		return 0, err
	}
	return time.Duration(n) * d, nil
}

func parseInt(s string) (int, error) {
	var neg bool
	if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("angka tidak valid: %s", s)
		}
		n = n*10 + int(c-'0')
	}
	if neg {
		n = -n
	}
	return n, nil
}
