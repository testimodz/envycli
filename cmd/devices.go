package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/testimodz/envycli/internal/device"
	"github.com/testimodz/envycli/internal/output"
	"github.com/testimodz/envycli/internal/store"
)

var (
	flagDevicesLong  bool
	flagDevicesWatch bool
	flagDevicesSave  bool
)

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
			fmt.Println("Tidak ada device terdeteksi. Pastikan USB debugging aktif / jalankan `envycli connect <ip:port>`.")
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
			android := in.AndroidVersion
			if android == "" {
				android = "-"
			} else if in.SDK != "" {
				android = fmt.Sprintf("%s (API %s)", android, in.SDK)
			}
			rows = append(rows, []string{in.Serial, model, conn, state, android})
		}
		output.Table(os.Stdout, []string{"SERIAL", "MODEL", "CONN", "STATE", "ANDROID"}, rows)

		if flagDevicesSave {
			if err := withDB(ctx, func(s *store.Store, _ *pgxpool.Pool) error {
				return s.UpsertDevices(ctx, infos)
			}); err != nil {
				return fmt.Errorf("simpan inventory ke DB: %w", err)
			}
			fmt.Println(output.Colorize(output.Gray, "inventory tersimpan ke PostgreSQL"))
		}
		return nil
	},
}

func init() {
	devicesCmd.Flags().BoolVarP(&flagDevicesLong, "long", "l", false, "ambil metadata lengkap via getprop (model, versi Android, SDK)")
	devicesCmd.Flags().BoolVar(&flagDevicesSave, "save", false, "simpan hasil deteksi ke PostgreSQL")
	rootCmd.AddCommand(devicesCmd)
}
