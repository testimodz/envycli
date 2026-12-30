package cmd

import (
	"context"

	"github.com/spf13/cobra"
)

var flagOpenDevices []string

var openCmd = &cobra.Command{
	Use:   "open <url>",
	Short: "Buka URL / deep link di semua device",
	Long: `Membuka URL atau deep link di semua device secara paralel.

Contoh:
  envy open https://example.com
  envy open myapp://screen/detail?id=123`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, flagOpenDevices)
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		results := parallelAction(ctx, serials,
			func(ctx context.Context, serial string) (string, error) {
				return c.Open(ctx, serial, args[0])
			}, "open "+args[0])
		exitIfFailed(results)
		return nil
	},
}

func init() {
	openCmd.Flags().StringSliceVarP(&flagOpenDevices, "device", "d", nil, "batasi ke serial device tertentu")
	rootCmd.AddCommand(openCmd)
}
