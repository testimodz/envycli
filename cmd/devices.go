package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/device"
	"github.com/testimodz/envy/internal/output"
	"github.com/testimodz/envy/internal/store"
)

var (
	flagDevicesLong  bool
	flagDevicesWatch bool
	flagDevicesSave  bool
	flagDevicesSaved bool
)

var devicesCmd = &cobra.Command{
	Use:   "devices",
	Short: "Deteksi semua device Android yang terhubung (USB & Wi-Fi ADB)",
	Long:  "Menjalankan `adb devices -l` dan menampilkan tabel device. Dengan --long, metadata diambil lewat getprop.",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		// --saved: tampilkan inventory dari PostgreSQL (termasuk yang offline) tanpa adb.
		if flagDevicesSaved {
			return withDB(ctx, func(s *store.Store, _ *pgxpool.Pool) error {
				infos, err := s.ListDevices(ctx, false)
				if err != nil {
					return err
				}
				if flagJSON {
					enc := json.NewEncoder(os.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(infos)
				}
				if len(infos) == 0 {
					fmt.Println("Belum ada inventory tersimpan. Jalankan `envy devices --save` dulu.")
					return nil
				}
				rows := make([][]string, 0, len(infos))
				for _, in := range infos {
					state := output.Colorize(output.Green, in.State)
					if !in.Online {
						state = output.Colorize(output.Red, in.State)
					}
					rows = append(rows, []string{in.Serial, dash(in.Model), in.Connection, state, dash(in.AndroidVersion), dash(in.SDK)})
				}
				output.Table(os.Stdout, []string{"SERIAL", "MODEL", "CONN", "STATE", "ANDROID", "SDK"}, rows)
				return nil
			})
		}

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

		// Ambil alias per serial dari DB (jika ada).
		aliasBySerial := map[string]string{}
		if getConfig().DatabaseURL != "" {
			if err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
				for _, in := range infos {
					name, err := s.GetAliasBySerial(ctx, in.Serial)
					if err != nil {
						continue // tidak punya alias, biarkan kosong
					}
					aliasBySerial[in.Serial] = name
				}
				return nil
			}); err != nil {
				return err
			}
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
			alias := aliasBySerial[in.Serial]
			if alias == "" {
				alias = "-"
			}
			rows = append(rows, []string{in.Serial, model, conn, state, alias})
		}
		output.Table(os.Stdout, []string{"SERIAL", "MODEL", "CONN", "STATE", "ALIAS"}, rows)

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
	devicesCmd.Flags().BoolVar(&flagDevicesSaved, "saved", false, "tampilkan inventory dari PostgreSQL (tanpa adb)")
	rootCmd.AddCommand(devicesCmd)
}
