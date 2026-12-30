package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/device"
	"github.com/testimodz/envy/internal/output"
)

var flagDevicesLong bool

var devicesCmd = &cobra.Command{
	Use:   "devices",
	Short: "Deteksi semua device Android yang terhubung (USB & Wi-Fi ADB)",
	Long:  "Menjalankan `adb devices -l` dan menampilkan tabel device. Dengan --long, metadata diambil lewat getprop.",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		c := newClient()

		raw, err := c.Devices(ctx)
		if err != nil {
			return err
		}
		if len(raw) == 0 {
			fmt.Println("Tidak ada device terdeteksi. Pastikan USB debugging aktif / jalankan `envy connect <ip:port>`.")
			return nil
		}

		infos := make([]device.Info, 0, len(raw))
		for _, d := range raw {
			if flagDevicesLong {
				infos = append(infos, device.Describe(ctx, c, d))
			} else {
				infos = append(infos, device.Info{
					Serial: d.Serial, Model: d.Model, Product: d.Product, Device: d.Device,
					Connection: d.Connection(), State: d.State, Online: d.Online(),
				})
			}
		}

		if flagJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(infos)
		}

		rows := make([][]string, 0, len(infos))
		for _, in := range infos {
			state := output.Colorize(output.Green, in.State)
			if !in.Online {
				state = output.Colorize(output.Yellow, in.State)
			}
			conn := in.Connection
			if conn == "tcp" {
				conn = output.Colorize(output.Cyan, conn)
			}
			model := in.Model
			if model == "" {
				model = "-"
			}
			rows = append(rows, []string{in.Serial, model, conn, state})
		}
		output.Table(os.Stdout, []string{"SERIAL", "MODEL", "CONN", "STATE"}, rows)
		return nil
	},
}

func init() {
	devicesCmd.Flags().BoolVarP(&flagDevicesLong, "long", "l", false, "ambil metadata lengkap via getprop (model, versi Android, SDK)")
	rootCmd.AddCommand(devicesCmd)
}
