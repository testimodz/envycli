package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/output"
)

var flagAliasDesc string

var aliasCmd = &cobra.Command{
	Use:   "alias",
	Short: "Kelola alias nama pendek untuk beberapa device",
	Long: `Alias memungkinkan pemanggilan device dengan nama pendek daripada serial panjang.

Contoh:
  envy alias add pixel-qa R58M123ABC 192.168.1.20:5555 --desc "pixel QA"
  envy alias add test Pixel1 pixel2 Pixel3
  envy install app.apk --device pixel-qa
  envy ls alias
  envy alias rm pixel-qa`,
}

var aliasAddCmd = &cobra.Command{
	Use:   "add <nama> <serial...>",
	Short: "Tambah atau perbarui alias untuk daftar serial",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		name := args[0]
		serials := args[1:]
		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			return s.UpsertAlias(ctx, name, flagAliasDesc, serials)
		})
	},
}

var aliasListCmd = &cobra.Command{
	Use:   "ls",
	Short: "Tampilkan semua alias",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			aliases, err := s.ListAliases(ctx)
			if err != nil {
				return err
			}
			if flagJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(aliases)
			}
			if len(aliases) == 0 {
				fmt.Println("Belum ada alias.")
				return nil
			}
			rows := make([][]string, 0, len(aliases))
			for _, a := range aliases {
				rows = append(rows, []string{a.Name, strings.Join(a.Serials, ", "), a.Description})
			}
			output.Table(os.Stdout, []string{"NAMA", "SERIAL", "KETERANGAN"}, rows)
			return nil
		})
	},
}

var aliasRmCmd = &cobra.Command{
	Use:   "rm <nama>",
	Short: "Hapus alias",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()
		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			return s.DeleteAlias(ctx, args[0])
		})
	},
}

func init() {
	aliasAddCmd.Flags().StringVar(&flagAliasDesc, "desc", "", "keterangan alias")
	aliasCmd.AddCommand(aliasAddCmd, aliasListCmd, aliasRmCmd)
	rootCmd.AddCommand(aliasCmd)
}
