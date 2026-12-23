package cmd

import (
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/testimodz/envycli/internal/adb"
	"github.com/testimodz/envycli/internal/store"
)

type storeAlias = store.Store
type poolAlias = pgxpool.Pool

func serialsOf(devs []adb.Device) []string {
	out := make([]string, 0, len(devs))
	for _, d := range devs {
		out = append(out, d.Serial)
	}
	return out
}

func splitLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}
