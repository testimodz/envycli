package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	flagPermDevices []string
	flagPermNoSave  bool
)

var permCmd = &cobra.Command{
	Use:   "perm <grant|revoke|list> <package> [izin]",
	Short: "Atur izin runtime aplikasi di semua device",
	Long: `Mengatur izin runtime (camera, location, storage, dll) di semua device.

Contoh:
  envy perm grant com.example.app android.permission.CAMERA
  envy perm revoke com.example.app android.permission.RECORD_AUDIO
  envy perm list com.example.app
  envy perm list`,
	Args: cobra.RangeArgs(1, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, flagPermDevices)
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		subcmd := args[0]
		var pkg, perm string
		if len(args) >= 2 {
			pkg = args[1]
		}
		if len(args) >= 3 {
			perm = args[2]
		}

		switch subcmd {
		case "grant", "revoke":
			if pkg == "" || perm == "" {
				return fmt.Errorf("perintah %s butuh <package> <izin>", subcmd)
			}
		case "list":
			// package opsional
		default:
			return fmt.Errorf("subcommand tidak dikenal: %s (pakai grant|revoke|list)", subcmd)
		}

		results, err := parallelAction(ctx, "perm:"+subcmd, pkg, map[string]any{"subcmd": subcmd, "package": pkg, "perm": perm}, serials, flagPermNoSave,
			func(ctx context.Context, serial string) (string, error) {
				return c.Perm(ctx, serial, subcmd, pkg, perm)
			}, "perm "+subcmd)
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

func init() {
	permCmd.Flags().StringSliceVarP(&flagPermDevices, "device", "d", nil, "batasi ke serial device tertentu")
	permCmd.Flags().BoolVar(&flagPermNoSave, "no-save", false, "jangan catat run ke PostgreSQL")
	rootCmd.AddCommand(permCmd)
}
