package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/adb"
	"github.com/testimodz/envy/internal/output"
)

var appDevices []string

func addAppFlags(c *cobra.Command, noSave *bool) {
	c.Flags().StringSliceVarP(&appDevices, "device", "d", nil, "batasi ke serial device tertentu")
	if noSave != nil {
		c.Flags().BoolVar(noSave, "no-save", false, "jangan catat run ke PostgreSQL")
	}
}

var uninstallCmd = &cobra.Command{
	Use:   "uninstall <package>",
	Short: "Uninstall package dari semua device secara paralel",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, appDevices)
		if err != nil {
			return err
		}
		pkg := args[0]
		results, err := parallelAction(ctx, "uninstall", pkg, nil, serialsOf(targets), flagAppNoSave,
			func(ctx context.Context, serial string) (string, error) { return c.Uninstall(ctx, serial, pkg) },
			"uninstall "+pkg)
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

var launchCmd = &cobra.Command{
	Use:   "launch <package>",
	Short: "Jalankan aplikasi (intent launcher) di semua device",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, appDevices)
		if err != nil {
			return err
		}
		pkg := args[0]
		results, err := parallelAction(ctx, "launch", pkg, nil, serialsOf(targets), flagAppNoSave,
			func(ctx context.Context, serial string) (string, error) { return c.Launch(ctx, serial, pkg) },
			"launch "+pkg)
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

var stopCmd = &cobra.Command{
	Use:   "stop <package>",
	Short: "Paksa berhenti aplikasi (am force-stop) di semua device",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, appDevices)
		if err != nil {
			return err
		}
		pkg := args[0]
		results, err := parallelAction(ctx, "stop", pkg, nil, serialsOf(targets), flagAppNoSave,
			func(ctx context.Context, serial string) (string, error) { return c.Stop(ctx, serial, pkg) },
			"stop "+pkg)
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

var clearCmd = &cobra.Command{
	Use:   "clear <package>",
	Short: "Hapus data aplikasi (pm clear) di semua device",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, appDevices)
		if err != nil {
			return err
		}
		pkg := args[0]
		results, err := parallelAction(ctx, "clear", pkg, nil, serialsOf(targets), flagAppNoSave,
			func(ctx context.Context, serial string) (string, error) { return c.Clear(ctx, serial, pkg) },
			"clear "+pkg)
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

var (
	flagAppsThirdParty bool
	flagAppsDiff       bool
	flagAppNoSave      bool
)

// appVersionRow adalah hasil list package satu device.
type appVersionRow struct {
	Serial string        `json:"serial"`
	Apps   []adb.AppInfo `json:"apps"`
}

var appsCmd = &cobra.Command{
	Use:   "apps",
	Short: "Daftar package terinstal di semua device + highlight perbedaan versi",
	Long: `Menjalankan pm list packages di setiap device online lalu menampilkan tabel
package × device. Dengan --diff, hanya package yang versinya berbeda antar device
(yang ditandai dengan *).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, appDevices)
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		perDevice := make([][]adb.AppInfo, len(serials))
		errs := make([]string, len(serials))
		for i, serial := range serials {
			apps, err := c.ListPackages(ctx, serial, flagAppsThirdParty)
			if err != nil {
				errs[i] = err.Error()
				continue
			}
			perDevice[i] = apps
		}

		if flagJSON {
			rows := make([]appVersionRow, 0, len(serials))
			for i, serial := range serials {
				rows = append(rows, appVersionRow{Serial: serial, Apps: perDevice[i]})
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(rows)
		}

		for i, serial := range serials {
			if errs[i] != "" {
				fmt.Fprintf(os.Stderr, "%s: gagal list packages: %s\n", output.Colorize(output.Red, serial), errs[i])
			}
		}

		// Kumpulkan semua package + versi per device.
		pkgSet := map[string]bool{}
		verByPkg := map[string]map[string]string{} // pkg -> serial -> version
		for i, serial := range serials {
			for _, a := range perDevice[i] {
				pkgSet[a.Package] = true
				if verByPkg[a.Package] == nil {
					verByPkg[a.Package] = map[string]string{}
				}
				verByPkg[a.Package][serial] = a.Version
			}
		}
		var pkgs []string
		for p := range pkgSet {
			pkgs = append(pkgs, p)
		}
		sort.Strings(pkgs)

		headers := append([]string{"PACKAGE"}, serials...)
		var rows [][]string
		diffCount := 0
		for _, p := range pkgs {
			versions := map[string]bool{}
			for _, s := range serials {
				if v, ok := verByPkg[p][s]; ok {
					versions[v] = true
				}
			}
			diff := len(versions) > 1
			if diff {
				diffCount++
			}
			if flagAppsDiff && !diff {
				continue
			}
			row := []string{p}
			for _, s := range serials {
				v, ok := verByPkg[p][s]
				if !ok {
					row = append(row, output.Colorize(output.Gray, "-"))
					continue
				}
				if v == "" {
					v = "installed"
				}
				if diff {
					row = append(row, output.Colorize(output.Yellow, v+"*"))
				} else {
					row = append(row, v)
				}
			}
			rows = append(rows, row)
		}

		output.Table(os.Stdout, headers, rows)
		fmt.Printf("%s %d package di %d device", output.Colorize(output.Bold, "Ringkasan:"), len(pkgs), len(serials))
		if diffCount > 0 {
			fmt.Printf(", %s dengan versi berbeda (*)", output.Colorize(output.Yellow, fmt.Sprintf("%d package", diffCount)))
		}
		fmt.Println()
		return nil
	},
}

func init() {
	addAppFlags(uninstallCmd, &flagAppNoSave)
	addAppFlags(launchCmd, &flagAppNoSave)
	addAppFlags(stopCmd, &flagAppNoSave)
	addAppFlags(clearCmd, &flagAppNoSave)
	addAppFlags(appsCmd, nil)
	appsCmd.Flags().BoolVar(&flagAppsThirdParty, "third-party", false, "hanya package third-party (-3)")
	appsCmd.Flags().BoolVar(&flagAppsDiff, "diff", false, "hanya tampilkan package yang versinya beda antar device")
	rootCmd.AddCommand(uninstallCmd, launchCmd, stopCmd, clearCmd, appsCmd)
}
