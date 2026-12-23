package adb

import (
	"bufio"
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

// TransferStream menjalankan perintah transfer (pull/push) dengan flag -p dan
// memanggil onProgress setiap kali adb melaporkan persentase.
func (c *binaryClient) TransferStream(ctx context.Context, serial string, total int64, onProgress ProgressFunc, args ...string) (string, error) {
	full := append([]string{"-s", serial}, args...)
	cmd := exec.CommandContext(ctx, c.path, full...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return "", err
	}

	var out strings.Builder
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var lastPct = -1
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		for i, b := range data {
			if b == '\n' || b == '\r' {
				return i + 1, data[:i], nil
			}
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		if pct, ok := ParseProgressLine(line); ok {
			if pct != lastPct {
				lastPct = pct
				if onProgress != nil {
					onProgress(total*int64(pct)/100, total)
				}
			}
			continue
		}
		out.WriteString(line)
		out.WriteString("\n")
	}
	if err := sc.Err(); err != nil {
		_ = cmd.Wait()
		return out.String(), err
	}
	waitErr := cmd.Wait()
	if waitErr != nil {
		if ctx.Err() != nil {
			return out.String(), ctx.Err()
		}
		code := 1
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			code = ee.ExitCode()
		}
		return out.String(), &CommandError{Args: full, ExitCode: code, Output: strings.TrimSpace(out.String()), Err: waitErr}
	}
	if lastPct < 100 && onProgress != nil && total > 0 {
		onProgress(total, total)
	}
	return out.String(), nil
}

func parsePIDs(out string) []int {
	var pids []int
	for _, f := range strings.Fields(out) {
		if n, err := strconv.Atoi(f); err == nil && n > 0 {
			pids = append(pids, n)
		}
	}
	return pids
}

func parsePS(out, pkg string) []int {
	var pids []int
	seen := map[int]bool{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		name := fields[len(fields)-1]
		if name == pkg || strings.HasPrefix(name, pkg+":") {
			if !seen[pid] {
				seen[pid] = true
				pids = append(pids, pid)
			}
		}
	}
	return pids
}
