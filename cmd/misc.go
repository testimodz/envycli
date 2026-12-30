package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var connectCmd = &cobra.Command{
	Use:   "connect <ip:port>",
	Short: "Sambungkan device Android lewat Wi-Fi ADB (adb connect)",
	Long: `Sambungkan device Android lewat Wi-Fi ADB (adb connect).

Contoh:
  envy connect 192.168.1.20:5555   sambungkan satu device`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		addr := args[0]
		newAddr, err := newClient().Connect(ctx, addr)
		if err != nil {
			return err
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
			addr = args[0]
		}
		out, err := newClient().Disconnect(ctx, addr)
		fmt.Print(out)
		return err
	},
}

func init() {
	rootCmd.AddCommand(connectCmd, disconnectCmd)
}
