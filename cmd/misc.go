package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/db"
	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/store"
)

var connectCmd = &cobra.Command{
	Use:   "connect <ip:port>",
	Short: "Sambungkan device Android lewat Wi-Fi ADB (adb connect)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		out, err := newClient().Connect(ctx, args[0])
		fmt.Print(out)
		return err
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
			addr = args[0]
		}
		out, err := newClient().Disconnect(ctx, addr)
		fmt.Print(out)
		return err
	},
}

var pairCmd = &cobra.Command{
	Use:   "pair <ip:port> <kode-pairing>",
	Short: "Pairing device lewat wireless debugging (adb pair)",
	Long: `Melakukan pairing device yang menunggu "Pair device with pairing code"
di pengaturan Wireless Debugging. Alamat dan kode ditampilkan di layar HP.
Setelah pairing berhasil, gunakan envy connect <ip:port>.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		out, err := newClient().Pair(ctx, args[0], args[1])
		fmt.Println(out)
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
)

var historyCmd = &cobra.Command{
	Use:   "history",
	Short: "Lihat riwayat run (install/shell/pull/push) dari PostgreSQL",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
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
	rootCmd.AddCommand(connectCmd, disconnectCmd, pairCmd, dbCmd, historyCmd)
}
