// Package store menyimpan device inventory, riwayat run, dan sesi logcat ke PostgreSQL.
package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/testimodz/envy/internal/device"
	"github.com/testimodz/envy/internal/run"
	"github.com/testimodz/envy/internal/scenario"
)

// Store membungkus operasi database envy.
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
	var err error
	if len(serials) > 0 {
		_, err = s.pool.Exec(ctx, `UPDATE devices SET online = FALSE, state = 'offline' WHERE NOT (serial = ANY($1))`, serials)
	}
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

// ScenarioStep menyimpan hasil satu langkah scenario untuk satu device.
type ScenarioStep struct {
	StepIndex  int    `json:"step_index"`
	Action     string `json:"action"`
	StepName   string `json:"step_name"`
	Serial     string `json:"serial"`
	Status     string `json:"status"`
	DurationMs int64  `json:"duration_ms"`
	Output     string `json:"output"`
	Error      string `json:"error"`
}

// RecordScenarioSteps menyimpan detail langkah scenario ke tabel scenario_steps.
func (s *Store) RecordScenarioSteps(ctx context.Context, runID int64, steps []scenario.StepResult) error {
	for _, st := range steps {
		_, err := s.pool.Exec(ctx, `
			INSERT INTO scenario_steps (run_id, step_index, action, target, serial, status, duration_ms, output, error)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			runID, st.StepIndex+1, st.Action, st.StepName, st.Serial, st.Status, st.Duration.Milliseconds(), st.Output, st.Error)
		if err != nil {
			return err
		}
	}
	return nil
}

// ListScenarioSteps mengembalikan detail langkah untuk run scenario tertentu.
func (s *Store) ListScenarioSteps(ctx context.Context, runID int64) ([]ScenarioStep, error) {
	rows, err := s.pool.Query(ctx, `SELECT step_index, action, target, serial, status, duration_ms, output, error FROM scenario_steps WHERE run_id=$1 ORDER BY step_index, serial`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScenarioStep
	for rows.Next() {
		var st ScenarioStep
		if err := rows.Scan(&st.StepIndex, &st.Action, &st.StepName, &st.Serial, &st.Status, &st.DurationMs, &st.Output, &st.Error); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// Alias adalah nama pendek untuk satu atau lebih serial device.
type Alias struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Serials     []string  `json:"serials"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// UpsertAlias menyimpan/memperbarui alias beserta member-nya.
func (s *Store) UpsertAlias(ctx context.Context, name, description string, serials []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Upsert alias.
		var aliasID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO aliases (name, description, updated_at)
			VALUES ($1,$2, now())
			ON CONFLICT (name) DO UPDATE SET
				description = EXCLUDED.description,
				updated_at = now()
			RETURNING id`, name, description).Scan(&aliasID)
		if err != nil {
			return err
		}

		// Ganti seluruh member lama.
		if _, err := tx.Exec(ctx, `DELETE FROM alias_members WHERE alias_id=$1`, aliasID); err != nil {
			return err
		}
		for _, sn := range serials {
			sn = strings.TrimSpace(sn)
			if sn == "" {
				continue
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO alias_members (alias_id, serial) VALUES ($1,$2)`, aliasID, sn)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteAlias menghapus alias dan member-nya.
func (s *Store) DeleteAlias(ctx context.Context, name string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM aliases WHERE name=$1`, name)
	return err
}

// ListAliases mengembalikan semua alias beserta member serial-nya.
func (s *Store) ListAliases(ctx context.Context) ([]Alias, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, description, created_at, updated_at FROM aliases ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alias
	for rows.Next() {
		var a Alias
		var id int64
		if err := rows.Scan(&id, &a.Name, &a.Description, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		// Ambil member serial.
		memberRows, err := s.pool.Query(ctx, `SELECT serial FROM alias_members WHERE alias_id=$1 ORDER BY serial`, id)
		if err != nil {
			return nil, err
		}
		for memberRows.Next() {
			var sn string
			if err := memberRows.Scan(&sn); err != nil {
				memberRows.Close()
				return nil, err
			}
			a.Serials = append(a.Serials, sn)
		}
		memberRows.Close()
		out = append(out, a)
	}
	return out, rows.Err()
}

// ResolveAlias mengubah nama alias menjadi daftar serial.
func (s *Store) ResolveAlias(ctx context.Context, name string) ([]string, error) {
	var id int64
	if err := s.pool.QueryRow(ctx, `SELECT id FROM aliases WHERE name=$1`, name).Scan(&id); err != nil {
		return nil, nil // alias tidak ada, bukan error
	}
	rows, err := s.pool.Query(ctx, `SELECT serial FROM alias_members WHERE alias_id=$1 ORDER BY serial`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sn string
		if err := rows.Scan(&sn); err != nil {
			return nil, err
		}
		out = append(out, sn)
	}
	return out, rows.Err()
}

// UpdateDeviceSerial memperbarui serial device di inventory (digunakan saat port Wi-Fi berubah setelah reboot).
func (s *Store) UpdateDeviceSerial(ctx context.Context, oldSerial, newSerial string) error {
	_, err := s.pool.Exec(ctx, `UPDATE devices SET serial=$1, last_seen_at=now() WHERE serial=$2`, newSerial, oldSerial)
	if err != nil {
		return err
	}
	// Juga update alias_members yang merujuk ke serial lama.
	_, err = s.pool.Exec(ctx, `UPDATE alias_members SET serial=$1 WHERE serial=$2`, newSerial, oldSerial)
	return err
}

// GetAliasBySerial mengembalikan nama alias yang terkait dengan serial tertentu.
func (s *Store) GetAliasBySerial(ctx context.Context, serial string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `
		SELECT a.name FROM aliases a
		JOIN alias_members m ON m.alias_id = a.id
		WHERE m.serial = $1 LIMIT 1`, serial).Scan(&name)
	if err != nil {
		return "", err
	}
	return name, nil
}

// RunRecord adalah satu baris riwayat run untuk ditampilkan di `envy history`.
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

// RunFilter menyaring riwayat run.
type RunFilter struct {
	Limit int
	Kind  string
	Since string // durasi relatif ("7d", "24h", "30m") atau tanggal "YYYY-MM-DD"
}

// parseSince mengubah string --since menjadi time.Time.
func parseSince(since string) (time.Time, error) {
	if since == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseDuration(since); err == nil {
		return time.Now().Add(-d), nil
	}
	// "7d" / "2w"
	if len(since) >= 2 {
		unit := since[len(since)-1]
		if n, err := time.ParseDuration(since[:len(since)-1] + "h"); err == nil {
			switch unit {
			case 'd':
				return time.Now().Add(-n * 24), nil
			case 'w':
				return time.Now().Add(-n * 24 * 7), nil
			}
		}
	}
	if t, err := time.ParseInLocation("2006-01-02", since, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("format --since tidak dikenal: %q (pakai 7d, 24h, 30m, atau 2026-12-01)", since)
}

// ListRuns mengembalikan riwayat run terbaru.
func (s *Store) ListRuns(ctx context.Context, limit int) ([]RunRecord, error) {
	return s.ListRunsFiltered(ctx, RunFilter{Limit: limit})
}

// ListRunsFiltered mengembalikan riwayat run dengan filter kind dan since.
func (s *Store) ListRunsFiltered(ctx context.Context, f RunFilter) ([]RunRecord, error) {
	if f.Limit <= 0 {
		f.Limit = 20
	}
	since, err := parseSince(f.Since)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.kind, r.target, r.status, r.started_at, COALESCE(r.finished_at, r.started_at),
		       COUNT(*) FILTER (WHERE rr.status = 'ok'),
		       COUNT(*) FILTER (WHERE rr.status = 'failed')
		FROM runs r LEFT JOIN run_results rr ON rr.run_id = r.id
		WHERE ($1 = '' OR r.kind = $1)
		  AND ($2::timestamptz IS NULL OR r.started_at >= $2)
		GROUP BY r.id ORDER BY r.id DESC LIMIT $3`, f.Kind, nullTime(since), f.Limit)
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

// RunRecord lengkap dengan kind, target, args untuk satu run.
type Run struct {
	ID         int64           `json:"id"`
	Kind       string          `json:"kind"`
	Target     string          `json:"target"`
	Args       json.RawMessage `json:"args"`
	Status     string          `json:"status"`
	StartedAt  time.Time       `json:"started_at"`
	FinishedAt time.Time       `json:"finished_at"`
}

// GetRun mengembalikan metadata satu run berdasarkan ID.
func (s *Store) GetRun(ctx context.Context, runID int64) (*Run, error) {
	var r Run
	var args []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, kind, target, args, status, started_at, COALESCE(finished_at, started_at)
		FROM runs WHERE id=$1`, runID).Scan(&r.ID, &r.Kind, &r.Target, &args, &r.Status, &r.StartedAt, &r.FinishedAt)
	if err != nil {
		return nil, err
	}
	r.Args = args
	return &r, nil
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

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// CommandHistoryRow adalah satu baris riwayat perintah shell.
type CommandHistoryRow struct {
	ID         int64     `json:"id"`
	Command    string    `json:"command"`
	Serial     string    `json:"serial"`
	ExitCode   int       `json:"exit_code"`
	DurationMs int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at"`
}

// ListCommandHistory mengembalikan riwayat perintah shell terbaru.
func (s *Store) ListCommandHistory(ctx context.Context, limit int) ([]CommandHistoryRow, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, command, serial, exit_code, duration_ms, created_at
		FROM command_history
		ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CommandHistoryRow
	for rows.Next() {
		var r CommandHistoryRow
		if err := rows.Scan(&r.ID, &r.Command, &r.Serial, &r.ExitCode, &r.DurationMs, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LogcatSessionRow adalah statistik satu sesi logcat.
type LogcatSessionRow struct {
	ID        int64     `json:"id"`
	Serial    string    `json:"serial"`
	Package   string    `json:"package"`
	PIDs      []int     `json:"pids"`
	Lines     int64     `json:"lines"`
	Filtered  int64     `json:"filtered"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at"`
}

// ListLogcatSessions mengembalikan statistik sesi logcat terbaru.
func (s *Store) ListLogcatSessions(ctx context.Context, limit int) ([]LogcatSessionRow, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, serial, package, pids, lines, filtered, started_at, ended_at
		FROM logcat_sessions
		ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LogcatSessionRow
	for rows.Next() {
		var r LogcatSessionRow
		if err := rows.Scan(&r.ID, &r.Serial, &r.Package, &r.PIDs, &r.Lines, &r.Filtered, &r.StartedAt, &r.EndedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CleanOldRuns menghapus run dan hasilnya yang lebih lama dari durasi yang diberikan.
func (s *Store) CleanOldRuns(ctx context.Context, dur time.Duration) (int64, error) {
	cutoff := time.Now().Add(-dur)
	res, err := s.pool.Exec(ctx, `
		DELETE FROM runs
		WHERE started_at < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

type errString string

func (e errString) Error() string { return string(e) }
