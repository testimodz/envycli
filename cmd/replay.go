package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/adb"
	"github.com/testimodz/envy/internal/run"
)

var (
	flagReplayFailedOnly bool
)

var replayCmd = &cobra.Command{
	Use:   "replay <run-id>",
	Short: "Ulangi run lama dari riwayat PostgreSQL",
	Long: `Ulangi run sebelumnya yang telah dicatat di PostgreSQL.

Contoh:
  envy replay 3                  ulangi seluruh run #3
  envy replay 3 --failed-only    ulangi hanya device yang gagal di run #3

Hanya run dengan kind install, uninstall, launch, stop, clear, shell, pull,
push, screencap, record, bugreport, dumpsys, dan reboot yang dapat di-replay.
Run scenario tidak dapat di-replay ulang (butuh file scenario asli).`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		var runID int64
		if _, err := fmt.Sscanf(args[0], "%d", &runID); err != nil {
			return &invalidFlagError{msg: "run-id harus berupa angka"}
		}

		return withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			r, err := s.GetRun(ctx, runID)
			if err != nil {
				return err
			}
			if r == nil {
				return fmt.Errorf("run #%d tidak ditemukan", runID)
			}

			// Ambil hasil per device.
			results, err := s.RunDetail(ctx, runID)
			if err != nil {
				return err
			}

			// Tentukan serial yang akan di-replay.
			var replaySerials []string
			for _, res := range results {
				if flagReplayFailedOnly && res.OK() {
					continue
				}
				replaySerials = append(replaySerials, res.Serial)
			}
			if len(replaySerials) == 0 {
				fmt.Println("Tidak ada device yang perlu di-replay.")
				return nil
			}

			c := newClient()
			targets, err := resolveTargets(ctx, c, replaySerials)
			if err != nil {
				return err
			}
			serials := serialsOf(targets)

			// Parsi args JSON dari run.
			var argsMap map[string]any
			if err := json.Unmarshal(r.Args, &argsMap); err != nil {
				return fmt.Errorf("gagal parsing args run: %w", err)
			}

			var job run.Job
			switch r.Kind {
			case "install":
				apks := argsSlice(argsMap["apks"])
				opts := parseInstallOpts(argsMap["opts"])
				if len(apks) == 0 {
					return fmt.Errorf("run #%d tidak memiliki APK untuk di-replay", runID)
				}
				job = func(ctx context.Context, serial string) (string, error) {
					for _, apk := range apks {
						if _, err := c.Install(ctx, serial, apk, opts); err != nil {
							return "", err
						}
					}
					return "", nil
				}
			case "uninstall", "launch", "stop", "clear":
				pkg := argsStr(argsMap["package"])
				if pkg == "" {
					return fmt.Errorf("run #%d tidak memiliki package untuk di-replay", runID)
				}
				job = func(ctx context.Context, serial string) (string, error) {
					switch r.Kind {
					case "uninstall":
						return c.Uninstall(ctx, serial, pkg)
					case "launch":
						return c.Launch(ctx, serial, pkg)
					case "stop":
						return c.Stop(ctx, serial, pkg)
					case "clear":
						return c.Clear(ctx, serial, pkg)
					}
					return "", nil
				}
			case "shell":
				command := argsStr(argsMap["command"])
				if command == "" {
					return fmt.Errorf("run #%d tidak memiliki command untuk di-replay", runID)
				}
				job = func(ctx context.Context, serial string) (string, error) {
					return c.Shell(ctx, serial, command)
				}
			case "pull":
				remote := argsStr(argsMap["remote"])
				local := argsStr(argsMap["local"])
				if remote == "" || local == "" {
					return fmt.Errorf("run #%d tidak memiliki remote/local untuk di-replay", runID)
				}
				job = func(ctx context.Context, serial string) (string, error) {
					dest := local
					if fi, err := os.Stat(local); err == nil && fi.IsDir() {
						dest = local
					}
					return c.Pull(ctx, serial, remote, dest)
				}
			case "push":
				local := argsStr(argsMap["local"])
				remote := argsStr(argsMap["remote"])
				if local == "" || remote == "" {
					return fmt.Errorf("run #%d tidak memiliki local/remote untuk di-replay", runID)
				}
				job = func(ctx context.Context, serial string) (string, error) {
					return c.Push(ctx, serial, local, remote)
				}
			case "reboot":
				mode := argsStr(argsMap["mode"])
				job = func(ctx context.Context, serial string) (string, error) {
					return c.Reboot(ctx, serial, mode)
				}
			case "screencap":
				outDir := argsStr(argsMap["out"])
				if outDir == "" {
					outDir = "screenshots"
				}
				job = func(ctx context.Context, serial string) (string, error) {
					n, err := c.Screencap(ctx, serial, filepath.Join(outDir, sanitizeFilename(serial)+".png"))
					if err != nil {
						return "", err
					}
					_ = n
					return filepath.Join(outDir, sanitizeFilename(serial)+".png"), nil
				}
			case "record":
				outDir := argsStr(argsMap["out"])
				if outDir == "" {
					outDir = "recordings"
				}
				seconds := 10
				if s, ok := argsMap["seconds"].(float64); ok {
					seconds = int(s)
				}
				job = func(ctx context.Context, serial string) (string, error) {
					remote := "/data/local/tmp/envy_record.mp4"
					if _, err := c.ScreenRecord(ctx, serial, remote, seconds); err != nil {
						return "", err
					}
					return c.Pull(ctx, serial, remote, filepath.Join(outDir, sanitizeFilename(serial)+".mp4"))
				}
			case "bugreport":
				outDir := argsStr(argsMap["out"])
				if outDir == "" {
					outDir = "bugreports"
				}
				job = func(ctx context.Context, serial string) (string, error) {
					dest := filepath.Join(outDir, sanitizeFilename(serial))
					if err := os.MkdirAll(dest, 0o755); err != nil {
						return "", err
					}
					return c.Bugreport(ctx, serial, dest, nil)
				}
			case "dumpsys":
				service := argsStr(argsMap["service"])
				if service == "" {
					return fmt.Errorf("run #%d tidak memiliki service untuk di-replay", runID)
				}
				job = func(ctx context.Context, serial string) (string, error) {
					return c.Shell(ctx, serial, "dumpsys "+service)
				}
			case "scenario":
				return fmt.Errorf("run scenario tidak dapat di-replay ulang (butuh file scenario asli)")
			default:
				return fmt.Errorf("run #%d dengan kind %q tidak dapat di-replay", runID, r.Kind)
			}

			title := fmt.Sprintf("replay #%d (%s)", runID, r.Kind)
			res, err := parallelAction(ctx, "replay:"+r.Kind, r.Target, argsMap, serials, false, job, title)
			if err != nil {
				return err
			}
			exitIfFailed(res)
			return nil
		})
	},
}

func argsSlice(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, i := range x {
			out = append(out, argsStr(i))
		}
		return out
	case string:
		if x == "" {
			return nil
		}
		return []string{x}
	default:
		return nil
	}
}

func argsStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return fmt.Sprintf("%v", x)
	default:
		return ""
	}
}

func parseInstallOpts(v any) adb.InstallOptions {
	opts := adb.InstallOptions{}
	m, ok := v.(map[string]any)
	if !ok {
		return opts
	}
	if b, ok := m["replace"].(bool); ok {
		opts.Replace = b
	}
	if b, ok := m["downgrade"].(bool); ok {
		opts.Downgrade = b
	}
	if b, ok := m["grant"].(bool); ok {
		opts.Grant = b
	}
	if b, ok := m["test"].(bool); ok {
		opts.Test = b
	}
	return opts
}

func init() {
	replayCmd.Flags().BoolVar(&flagReplayFailedOnly, "failed-only", false, "ulangi hanya device yang gagal")
	rootCmd.AddCommand(replayCmd)
}
