// Package shell menjalankan perintah shell serentak ke banyak device.
package shell

import (
	"context"
	"strings"

	"github.com/testimodz/envycli/internal/adb"
	"github.com/testimodz/envycli/internal/run"
)

// Exec menjalankan command (satu string utuh, dikirim apa adanya ke adb shell)
// ke semua serial secara paralel.
func Exec(ctx context.Context, c *adb.Client, serials []string, concurrency int, command string) []run.Result {
	return run.Parallel(ctx, serials, concurrency, func(ctx context.Context, serial string) (string, error) {
		return c.Shell(ctx, serial, command)
	})
}

// JoinArgs menggabungkan argumen menjadi satu perintah shell.
func JoinArgs(args []string) string { return strings.Join(args, " ") }
