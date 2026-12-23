package cmd

import (
	"context"

	"github.com/spf13/cobra"
)

var (
	flagInputDevices []string
	flagInputNoSave  bool
)

var inputCmd = &cobra.Command{
	Use:   "input <action> [args...]",
	Short: "Kirim input event (tap, swipe, text, key) ke semua device",
	Long: `Mengirim input event Android ke semua device secara paralel.

Contoh:
  envy input tap 500 1000          tap koordinat (x y)
  envy input swipe 100 100 500 500 geser dari (x1 y1) ke (x2 y2)
  envy input text "halo dunia"     ketik teks
  envy input key 3                 tekan tombol (kode keyevent, mis. 3 = HOME)`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		c := newClient()
		targets, err := resolveTargets(ctx, c, flagInputDevices)
		if err != nil {
			return err
		}
		serials := serialsOf(targets)

		results, err := parallelAction(ctx, "input", args[0], args, serials, flagInputNoSave,
			func(ctx context.Context, serial string) (string, error) {
				return c.Input(ctx, serial, args[0], args[1:]...)
			}, "input "+args[0])
		if err != nil {
			return err
		}
		exitIfFailed(results)
		return nil
	},
}

func init() {
	inputCmd.Flags().StringSliceVarP(&flagInputDevices, "device", "d", nil, "batasi ke serial device tertentu")
	inputCmd.Flags().BoolVar(&flagInputNoSave, "no-save", false, "jangan catat run ke PostgreSQL")
	rootCmd.AddCommand(inputCmd)
}
