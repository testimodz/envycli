// Package scenario membaca file YAML scenario dan menjalankan langkah-langkahnya ke semua device.
package scenario

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/testimodz/envy/internal/adb"
)

// Step adalah satu langkah dalam scenario. Action yang didukung:
//
//	install     (path: app.apk)          install APK
//	uninstall   (package: com.x)         uninstall package
//	launch      (package: com.x)         jalankan app
//	stop        (package: com.x)         force-stop
//	clear       (package: com.x)         pm clear
//	shell       (command: "...")         jalankan shell
//	pull        (remote: /path, local: dir)
//	push        (local: path, remote: /path)
//	screencap   (local: dir, optional)
//	wait        (seconds: 2)             sleep
//	logcat      (package: com.x, duration: 5) — bukan streaming; tidak didukung di scenario (pakai command terpisah)
type Step struct {
	Name     string `yaml:"name"`
	Action   string `yaml:"action"`
	Path     string `yaml:"path"`
	Package  string `yaml:"package"`
	Command  string `yaml:"command"`
	Remote   string `yaml:"remote"`
	Local    string `yaml:"local"`
	Seconds  int    `yaml:"seconds"`
	Optional bool   `yaml:"optional"`
}

// Scenario adalah isi file YAML.
type Scenario struct {
	Name  string `yaml:"name"`
	Steps []Step `yaml:"steps"`
}

// StepResult adalah hasil satu step pada satu device.
type StepResult struct {
	StepIndex int           `json:"step_index"`
	StepName  string        `json:"step"`
	Action    string        `json:"action"`
	Serial    string        `json:"serial"`
	Status    string        `json:"status"` // ok | failed | skipped
	Duration  time.Duration `json:"duration"`
	Output    string        `json:"output"`
	Error     string        `json:"error,omitempty"`
}

// Load membaca file YAML scenario.
func Load(path string) (*Scenario, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sc Scenario
	if err := yaml.Unmarshal(b, &sc); err != nil {
		return nil, fmt.Errorf("parse scenario %s: %w", path, err)
	}
	if len(sc.Steps) == 0 {
		return nil, fmt.Errorf("scenario %s tidak punya steps", path)
	}
	baseDir := filepath.Dir(path)
	for i := range sc.Steps {
		sc.Steps[i].Action = strings.ToLower(strings.TrimSpace(sc.Steps[i].Action))
		if err := validate(&sc.Steps[i]); err != nil {
			return nil, fmt.Errorf("step #%d (%s): %w", i+1, sc.Steps[i].Action, err)
		}
		// Path relatif di-resolve terhadap direktori file scenario.
		if sc.Steps[i].Path != "" && !filepath.IsAbs(sc.Steps[i].Path) {
			sc.Steps[i].Path = filepath.Join(baseDir, sc.Steps[i].Path)
		}
		if sc.Steps[i].Local != "" && !filepath.IsAbs(sc.Steps[i].Local) {
			sc.Steps[i].Local = filepath.Join(baseDir, sc.Steps[i].Local)
		}
	}
	return &sc, nil
}

func validate(s *Step) error {
	switch s.Action {
	case "install", "push":
		if s.Path == "" && s.Local == "" {
			return fmt.Errorf("butuh 'path' (atau 'local')")
		}
	case "uninstall", "launch", "stop", "clear":
		if s.Package == "" {
			return fmt.Errorf("butuh 'package'")
		}
	case "shell":
		if s.Command == "" {
			return fmt.Errorf("butuh 'command'")
		}
	case "pull":
		if s.Remote == "" {
			return fmt.Errorf("butuh 'remote'")
		}
	case "screencap", "wait":
		// tidak wajib field
	default:
		return fmt.Errorf("action tidak dikenal (install|uninstall|launch|stop|clear|shell|pull|push|screencap|wait)")
	}
	return nil
}

// Runner menjalankan scenario ke daftar serial.
type Runner struct {
	Client      *adb.Client
	Concurrency int
	Serial      []string
	OutDir      string // basis output untuk pull/screencap (default: direktori kerja)
}

// Run menjalankan semua step berurutan; di dalam satu step, semua device paralel.
// Berhenti lebih awal jika step non-optional gagal di semua device (abortOnFail).
func (r *Runner) Run(ctx context.Context, sc *Scenario, onStep func(res StepResult)) ([]StepResult, error) {
	var all []StepResult
	dir := r.OutDir
	if dir == "" {
		dir = "."
	}

	for i, step := range sc.Steps {
		if err := ctx.Err(); err != nil {
			return all, err
		}
		results := make([]StepResult, len(r.Serial))
		// Jalankan paralel dengan batas konkurensi.
		sem := make(chan struct{}, max(1, r.Concurrency))
		done := make(chan int, len(r.Serial))
		for idx, serial := range r.Serial {
			go func(idx int, serial string) {
				sem <- struct{}{}
				defer func() { <-sem }()
				res := r.runStep(ctx, i, step, serial, dir)
				results[idx] = res
				done <- idx
			}(idx, serial)
		}
		for range r.Serial {
			<-done
		}
		for _, res := range results {
			all = append(all, res)
			if onStep != nil {
				onStep(res)
			}
		}
		// Hentikan scenario bila step non-optional gagal di SEMUA device.
		if !step.Optional {
			okCount := 0
			for _, res := range results {
				if res.Status == "ok" {
					okCount++
				}
			}
			if okCount == 0 {
				return all, fmt.Errorf("scenario berhenti di step #%d (%s): gagal di semua device", i+1, stepLabel(step, i))
			}
		}
	}
	return all, nil
}

func stepLabel(s Step, i int) string {
	if s.Name != "" {
		return s.Name
	}
	return fmt.Sprintf("%d:%s", i+1, s.Action)
}

func (r *Runner) runStep(ctx context.Context, idx int, step Step, serial, outDir string) StepResult {
	start := time.Now()
	res := StepResult{StepIndex: idx, StepName: stepLabel(step, idx), Action: step.Action, Serial: serial}
	var (
		out string
		err error
	)
	switch step.Action {
	case "install":
		path := step.Path
		if path == "" {
			path = step.Local
		}
		out, err = r.Client.Install(ctx, serial, path, adb.InstallOptions{Replace: true})
	case "uninstall":
		out, err = r.Client.Uninstall(ctx, serial, step.Package)
	case "launch":
		out, err = r.Client.Launch(ctx, serial, step.Package)
	case "stop":
		out, err = r.Client.Stop(ctx, serial, step.Package)
	case "clear":
		out, err = r.Client.Clear(ctx, serial, step.Package)
	case "shell":
		out, err = r.Client.Shell(ctx, serial, step.Command)
	case "pull":
		local := step.Local
		if local == "" {
			local = outDir
		}
		local = filepath.Join(local, serial)
		if mkErr := os.MkdirAll(local, 0o755); mkErr != nil {
			err = mkErr
			break
		}
		out, err = r.Client.Pull(ctx, serial, step.Remote, local)
	case "push":
		local := step.Local
		if local == "" {
			local = step.Path
		}
		out, err = r.Client.Push(ctx, serial, local, step.Remote)
	case "screencap":
		local := step.Local
		if local == "" {
			local = outDir
		}
		local = filepath.Join(local, serial)
		if mkErr := os.MkdirAll(local, 0o755); mkErr != nil {
			err = mkErr
			break
		}
		path := filepath.Join(local, "screencap_"+strconv.FormatInt(time.Now().Unix(), 10)+".png")
		_, err = r.Client.Screencap(ctx, serial, path)
		out = path
	case "wait":
		secs := step.Seconds
		if secs <= 0 {
			secs = 1
		}
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(time.Duration(secs) * time.Second):
			out = fmt.Sprintf("waited %ds", secs)
		}
	}
	res.Duration = time.Since(start)
	res.Output = strings.TrimSpace(out)
	if err != nil {
		res.Status = "failed"
		res.Error = err.Error()
	} else {
		res.Status = "ok"
	}
	return res
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
