package cmd

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/testimodz/envy/internal/store"
)

var (
	flagReportFormat string
	flagReportOut    string
	flagReportLimit  int
	flagReportKind   string
	flagReportSince  string
)

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Export riwayat run ke CSV, JSON, atau HTML",
	Long: `Mengambil riwayat run dari PostgreSQL dan menulis laporan ke stdout atau file.

Contoh:
  envy report --format csv --out report.csv
  envy report --format html --out report.html --kind install --since 7d
  envy report --format json --limit 100`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := signalContext()
		defer cancel()

		format := strings.ToLower(flagReportFormat)
		if format == "" {
			format = "table"
		}
		switch format {
		case "table", "csv", "json", "html":
		default:
			return &invalidFlagError{msg: "--format harus table|csv|json|html"}
		}

		var runs []store.RunRecord
		err := withDB(ctx, func(s *storeAlias, _ *poolAlias) error {
			var qErr error
			runs, qErr = s.ListRunsFiltered(ctx, store.RunFilter{Limit: flagReportLimit, Kind: flagReportKind, Since: flagReportSince})
			return qErr
		})
		if err != nil {
			return err
		}

		var w *os.File = os.Stdout
		if flagReportOut != "" {
			f, err := os.Create(flagReportOut)
			if err != nil {
				return err
			}
			defer f.Close()
			w = f
		}

		switch format {
		case "table":
			if len(runs) == 0 {
				fmt.Println("Belum ada riwayat run.")
				return nil
			}
			tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tKIND\tTARGET\tSTATUS\tOK\tFAIL\tMULAI\tSELESAI")
			for _, r := range runs {
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%d\t%s\t%s\n", r.ID, r.Kind, r.Target, r.Status, r.OK, r.Failed,
					r.StartedAt.Local().Format(time.RFC3339), r.FinishedAt.Local().Format(time.RFC3339))
			}
			return tw.Flush()

		case "json":
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			return enc.Encode(runs)

		case "csv":
			cw := csv.NewWriter(w)
			_ = cw.Write([]string{"id", "kind", "target", "status", "ok", "failed", "started_at", "finished_at"})
			for _, r := range runs {
				_ = cw.Write([]string{
					fmt.Sprint(r.ID), r.Kind, r.Target, r.Status,
					fmt.Sprint(r.OK), fmt.Sprint(r.Failed),
					r.StartedAt.Format(time.RFC3339), r.FinishedAt.Format(time.RFC3339),
				})
			}
			cw.Flush()
			return cw.Error()

		case "html":
			return writeHTMLReport(w, runs)
		}
		return nil
	},
}

func writeHTMLReport(w *os.File, runs []store.RunRecord) error {
	okN, failN, partialN := 0, 0, 0
	for _, r := range runs {
		switch r.Status {
		case "ok":
			okN++
		case "failed":
			failN++
		case "partial":
			partialN++
		}
	}
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="id"><head><meta charset="utf-8"><title>Envy Report</title>
<style>
body{font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;margin:2rem;color:#1f2328;background:#fff}
h1{margin:0 0 .25rem} .sub{color:#656d76;margin-bottom:1.5rem}
.cards{display:flex;gap:1rem;margin-bottom:1.5rem;flex-wrap:wrap}
.card{border:1px solid #d0d7de;border-radius:8px;padding:.75rem 1.25rem;min-width:120px}
.card .n{font-size:1.6rem;font-weight:600} .card .l{color:#656d76;font-size:.85rem}
table{border-collapse:collapse;width:100%;font-size:.9rem}
th,td{border:1px solid #d0d7de;padding:.45rem .6rem;text-align:left;vertical-align:top}
th{background:#f6f8fa}
.st-ok{color:#1a7f37;font-weight:600}.st-failed{color:#cf222e;font-weight:600}.st-partial{color:#9a6700;font-weight:600}
tr:nth-child(even) td{background:#fafbfc}
</style></head><body>`)
	b.WriteString(`<h1>Envy CLI — Laporan Riwayat Run</h1>`)
	b.WriteString(fmt.Sprintf(`<div class="sub">Dibuat %s · %d run</div>`, time.Now().Format("2006-01-02 15:04:05"), len(runs)))
	b.WriteString(`<div class="cards">`)
	b.WriteString(fmt.Sprintf(`<div class="card"><div class="n">%d</div><div class="l">Total run</div></div>`, len(runs)))
	b.WriteString(fmt.Sprintf(`<div class="card"><div class="n st-ok">%d</div><div class="l">OK</div></div>`, okN))
	b.WriteString(fmt.Sprintf(`<div class="card"><div class="n st-partial">%d</div><div class="l">Partial</div></div>`, partialN))
	b.WriteString(fmt.Sprintf(`<div class="card"><div class="n st-failed">%d</div><div class="l">Failed</div></div>`, failN))
	b.WriteString(`</div>`)
	b.WriteString(`<table><thead><tr><th>ID</th><th>Kind</th><th>Target</th><th>Status</th><th>OK</th><th>Failed</th><th>Mulai</th><th>Selesai</th></tr></thead><tbody>`)
	for _, r := range runs {
		b.WriteString(fmt.Sprintf(`<tr><td>%d</td><td>%s</td><td>%s</td><td class="st-%s">%s</td><td>%d</td><td>%d</td><td>%s</td><td>%s</td></tr>`,
			r.ID, html.EscapeString(r.Kind), html.EscapeString(r.Target), html.EscapeString(r.Status), html.EscapeString(r.Status),
			r.OK, r.Failed, r.StartedAt.Local().Format("2006-01-02 15:04:05"), r.FinishedAt.Local().Format("2006-01-02 15:04:05")))
	}
	b.WriteString(`</tbody></table></body></html>`)
	_, err := w.WriteString(b.String())
	return err
}

func init() {
	reportCmd.Flags().StringVarP(&flagReportFormat, "format", "f", "table", "format output: table|csv|json|html")
	reportCmd.Flags().StringVarP(&flagReportOut, "out", "o", "", "file output (default stdout)")
	reportCmd.Flags().IntVarP(&flagReportLimit, "limit", "n", 100, "jumlah run terbaru")
	reportCmd.Flags().StringVar(&flagReportKind, "kind", "", "filter jenis run")
	reportCmd.Flags().StringVar(&flagReportSince, "since", "", "filter waktu (mis. 7d, 24h, 2026-12-01)")
	rootCmd.AddCommand(reportCmd)
}
