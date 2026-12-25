package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/run"
	"github.com/testimodz/envy/internal/shell"
)

var (
	flagShellDevices []string
	flagShellQuiet   bool
)

var shellCmd = &cobra.Command{
	Use:   "shell <command...>",
	Short: "Jalankan perintah shell serentak ke semua device",
	Long: `Menjalankan perintah shell ke setiap device online secara paralel.

Contoh:
  envy shell pm list packages -3
  envy shell getprop ro.build.version.release
  envy shell "dumpsys battery | grep level"`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		c := newClient()
		targets, err := resolveTargets(ctx, c, flagShellDevices)
		if err != nil {
			return err
		}
		serials := serialsOf(targets)
		command := shell.JoinArgs(args)

		results := shell.Exec(ctx, c, serials, getConfig().Concurrency, command)

		if flagJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(results)
		} else {
			multi := len(serials) > 1
			for _, r := range results {
				if multi && !flagShellQuiet {
					head := output.Colorize(output.Bold+output.Cyan, "=== "+r.Serial+" ===")
					status := output.Colorize(output.Green, "ok")
					if !r.OK() {
						status = output.Colorize(output.Red, fmt.Sprintf("exit %d", r.ExitCode))
					}
					fmt.Printf("%s (%s, %.1fs)\n", head, status, r.Duration.Seconds())
				}
				if !flagShellQuiet {
					out := strings.TrimRight(r.Output, "\n")
					if out != "" {
						fmt.Println(out)
					}
					if !r.OK() && r.ErrorMsg != "" && strings.TrimSpace(r.Output) == "" {
						fmt.Println(output.Colorize(output.Red, r.ErrorMsg))
					}
				}
			}
			sum := run.Summarize(results)
			if multi && !flagShellQuiet {
				fmt.Printf("\n%s %d/%d device sukses\n", output.Colorize(output.Bold, "Ringkasan:"), sum.OK, sum.Total)
			}
		}

		if run.Summarize(results).Failed > 0 {
			os.Exit(1)
		}
		return nil
	},
}

func init() {
	shellCmd.Flags().StringSliceVarP(&flagShellDevices, "device", "d", nil, "batasi ke serial device tertentu (boleh diulang)")
	shellCmd.Flags().BoolVarP(&flagShellQuiet, "quiet", "q", false, "hanya tampilkan output (tanpa header/summary)")
	rootCmd.AddCommand(shellCmd)
}
