package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/scenario"
)

var (
	flagRunDevices []string
	flagRunOut     string
)

var runCmd = &cobra.Command{
	Use:   "run <scenario.yaml>",
	Short: "Jalankan scenario YAML (install → clear → launch → shell → screencap → pull) ke semua device",
	Long: `Menjalankan urutan langkah dari file YAML ke semua device online.

Contoh scenario.yaml:
  name: smoke-test
  steps:
    - action: install
      path: app.apk
    - action: clear
      package: com.example.app
    - action: launch
      package: com.example.app
    - action: wait
      seconds: 3
    - action: shell
      command: dumpsys activity activities | grep mResumedActivity
    - action: screencap
    - action: pull
      remote: /sdcard/Download/log.txt
      optional: true

Setiap langkah dijalankan paralel ke semua device.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		sc, err := scenario.Load(args[0])
		if err != nil {
			return err
		}
		c := newClient()
		targets, err := resolveTargets(ctx, c, flagRunDevices)
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		outDir := flagRunOut
		if outDir == "" {
			outDir = filepath.Join("scenario_out", fmt.Sprintf("%s_%s", sanitizeFilename(sc.Name), time.Now().Format("20060102_150405")))
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		runner := &scenario.Runner{Client: c, Concurrency: getConfig().Concurrency, Serial: serials, OutDir: outDir}
		stepResults := map[int][]scenario.StepResult{}
		var ordered []scenario.StepResult
		var stepOrder []int

		_, runErr := runner.Run(ctx, sc, func(res scenario.StepResult) {
			if _, seen := stepResults[res.StepIndex]; !seen {
				stepOrder = append(stepOrder, res.StepIndex)
			}
			stepResults[res.StepIndex] = append(stepResults[res.StepIndex], res)
			ordered = append(ordered, res)
			if !flagJSON {
				detail := firstNonEmptyLine(res.Output)
				if res.Error != "" {
					detail = lastLine(res.Error)
				}
				fmt.Printf("  [%s] %-10s %-24s %-20s %6.1fs  %s\n",
					res.Status, res.Action, res.Serial, truncate(res.StepName, 20), res.Duration.Seconds(), detail)
			}
		})

		if flagJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(ordered)
		} else {
			fmt.Println()
			// Ringkasan per step.
			rows := make([][]string, 0, len(stepOrder))
			for _, idx := range stepOrder {
				group := stepResults[idx]
				okN := 0
				for _, r := range group {
					if r.Status == "ok" {
						okN++
					}
				}
				status := output.Colorize(output.Green, "OK")
				if okN == 0 {
					status = output.Colorize(output.Red, "FAILED")
				} else if okN < len(group) {
					status = output.Colorize(output.Yellow, "PARTIAL")
				}
				rows = append(rows, []string{
					fmt.Sprintf("#%d", idx+1),
					group[0].Action,
					truncate(group[0].StepName, 30),
					status,
					fmt.Sprintf("%d/%d", okN, len(group)),
				})
			}
			output.Table(os.Stdout, []string{"STEP", "ACTION", "NAMA", "STATUS", "DEVICE OK"}, rows)
			fmt.Printf("%s %d langkah × %d device, output di %s\n", output.Colorize(output.Bold, "Scenario:"), len(sc.Steps), len(serials), outDir)
			if runErr != nil {
				fmt.Println(output.Colorize(output.Red, "Dihentikan: "+runErr.Error()))
			}
		}

		if runErr != nil {
			os.Exit(1)
		}
		for _, r := range ordered {
			if r.Status != "ok" {
				os.Exit(1)
			}
		}
		return nil
	},
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func init() {
	runCmd.Flags().StringSliceVarP(&flagRunDevices, "device", "d", nil, "batasi ke serial device tertentu")
	runCmd.Flags().StringVarP(&flagRunOut, "out", "o", "", "direktori output (default scenario_out/<nama>_<timestamp>)")
	rootCmd.AddCommand(runCmd)
}
