// Package migrations menyimpan file SQL migrasi yang di-embed ke binary.
package migrations

import "embed"

// FS berisi seluruh file *.sql di direktori ini, diurutkan berdasarkan nama file.
//
//go:embed *.sql
var FS embed.FS
