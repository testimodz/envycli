// Package store menyimpan device inventory, riwayat run, dan sesi logcat ke PostgreSQL.
package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/testimodz/envycli/internal/device"
	"github.com/testimodz/envycli/internal/run"
)

// Store membungkus operasi database envycli.
type Store struct {
	pool *pgxpool.Pool
}

// New membuat Store dari pool yang sudah terhubung.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// UpsertDevices menyimpan/memperbarui daftar device yang terdeteksi.
func (s *Store) UpsertDevices(ctx context.Context, infos []device.Info) error {
	for _, in := range infos {
		_, err := s.pool.Exec(ctx, `
			INSERT INTO devices (serial, model, product, device, android_version, sdk, connection, state, online, last_seen_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9, now())
			ON CONFLICT (serial) DO UPDATE SET
				model = EXCLUDED.model,
				product = EXCLUDED.product,
				device = EXCLUDED.device,
				android_version = EXCLUDED.android_version,
				sdk = EXCLUDED.sdk,
				connection = EXCLUDED.connection,
				state = EXCLUDED.state,
				online = EXCLUDED.online,
				last_seen_at = now()`,
			in.Serial, in.Model, in.Product, in.Device, in.AndroidVersion, in.SDK, in.Connection, in.State, in.Online)
		if err != nil {
			return err
		}
	}
	// Tandai device yang tidak terlihat lagi sebagai offline.
	serials := make([]string, 0, len(infos))
	for _, in := range infos {
		serials = append(serials, in.Serial)
	}
	_, err := s.pool.Exec(ctx, `UPDATE devices SET online = FALSE, state = 'offline' WHERE NOT (serial = ANY($1))`, serials)
	return err
}

// ListDevices mengembalikan inventory device dari DB.
func (s *Store) ListDevices(ctx context.Context, onlyOnline bool) ([]device.Info, error) {
	q := `SELECT serial, model, product, device, android_version, sdk, connection, state, online FROM devices`
	if onlyOnline {
		q += ` WHERE online = TRUE`
	}
	q += ` ORDER BY serial`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []device.Info
	for rows.Next() {
		var d device.Info
		if err := rows.Scan(&d.Serial, &d.Model, &d.Product, &d.Device, &d.AndroidVersion, &d.SDK, &d.Connection, &d.State, &d.Online); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// StartRun mencatat awal sebuah run (install/shell/pull/push) dan mengembalikan id-nya.
func (s *Store) StartRun(ctx context.Context, kind, target string, args any) (int64, error) {
	b, _ := json.Marshal(args)
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO runs (kind, target, args) VALUES ($1,$2,$3) RETURNING id`, kind, target, b).Scan(&id)
	return id, err
}

// FinishRun menyimpan hasil tiap device dan menandai run selesai.
func (s *Store) FinishRun(ctx context.Context, runID int64, results []run.Result) error {
	for _, r := range results {
		status := "ok"
		if !r.OK() {
			status = "failed"
		}
		_, err := s.pool.Exec(ctx, `
			INSERT INTO run_results (run_id, serial, status, exit_code, duration_ms, output, error)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			runID, r.Serial, status, r.ExitCode, r.Duration.Milliseconds(), r.Output, r.ErrorMsg)
		if err != nil {
			return err
		}
	}
	sum := run.Summarize(results)
	overall := "ok"
	if sum.Failed > 0 && sum.OK > 0 {
		overall = "partial"
	} else if sum.Failed > 0 {
		overall = "failed"
	}
	_, err := s.pool.Exec(ctx, `UPDATE runs SET status=$1, finished_at=now() WHERE id=$2`, overall, runID)
	return err
}

// RecordCommand mencatat satu perintah shell ke command_history.
func (s *Store) RecordCommand(ctx context.Context, command, serial string, exitCode int, dur time.Duration) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO command_history (command, serial, exit_code, duration_ms) VALUES ($1,$2,$3,$4)`,
		command, serial, exitCode, dur.Milliseconds())
	return err
}

// RecordLogcatSession mencatat sesi logcat yang selesai.
func (s *Store) RecordLogcatSession(ctx context.Context, serial, pkg string, pids []int, lines, filtered int64, started, ended time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO logcat_sessions (serial, package, pids, lines, filtered, started_at, ended_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, serial, pkg, pids, lines, filtered, started, ended)
	return err
}

// RunRecord adalah satu baris riwayat run untuk ditampilkan di `envycli history`.
type RunRecord struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	Target     string    `json:"target"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OK         int       `json:"ok"`
	Failed     int       `json:"failed"`
}

// ListRuns mengembalikan riwayat run terbaru.
func (s *Store) ListRuns(ctx context.Context, limit int) ([]RunRecord, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.kind, r.target, r.status, r.started_at, COALESCE(r.finished_at, r.started_at),
		       COUNT(*) FILTER (WHERE rr.status = 'ok'),
		       COUNT(*) FILTER (WHERE rr.status = 'failed')
		FROM runs r LEFT JOIN run_results rr ON rr.run_id = r.id
		GROUP BY r.id ORDER BY r.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunRecord
	for rows.Next() {
		var r RunRecord
		if err := rows.Scan(&r.ID, &r.Kind, &r.Target, &r.Status, &r.StartedAt, &r.FinishedAt, &r.OK, &r.Failed); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RunDetail mengembalikan hasil per device untuk satu run.
func (s *Store) RunDetail(ctx context.Context, runID int64) ([]run.Result, error) {
	rows, err := s.pool.Query(ctx, `SELECT serial, status, exit_code, duration_ms, output, error FROM run_results WHERE run_id=$1 ORDER BY serial`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []run.Result
	for rows.Next() {
		var (
			serial, status, output, errMsg string
			exitCode                       int
			durMs                          int64
		)
		if err := rows.Scan(&serial, &status, &exitCode, &durMs, &output, &errMsg); err != nil {
			return nil, err
		}
		r := run.Result{Serial: serial, Output: output, ErrorMsg: errMsg, ExitCode: exitCode, Duration: time.Duration(durMs) * time.Millisecond}
		if status != "ok" {
			r.Err = errString(errMsg)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type errString string

func (e errString) Error() string { return string(e) }
