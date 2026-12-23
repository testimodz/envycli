package adb

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// ProgressFunc menerima jumlah byte yang sudah ditransfer (cur) dan total (0 = tidak diketahui).
type ProgressFunc func(cur, total int64)

var (
	// "[ 45%] /sdcard/file" — format adb -p klasik.
	bracketPct = regexp.MustCompile(`\[\s*(\d{1,3})%\]\s*(.*)`)
	// "file.txt: 45%" atau "45%" — format sebagian versi platform-tools.
	colonPct = regexp.MustCompile(`^(.*?):\s*(\d{1,3})%\s*$`)
)

// ParseProgressLine mem-parsing satu baris output adb -p menjadi persen (0..100).
func ParseProgressLine(line string) (int, bool) {
	line = strings.TrimSpace(line)
	if m := bracketPct.FindStringSubmatch(line); m != nil {
		if p, err := strconv.Atoi(m[1]); err == nil && p >= 0 && p <= 100 {
			return p, true
		}
	}
	if m := colonPct.FindStringSubmatch(line); m != nil {
		if p, err := strconv.Atoi(m[2]); err == nil && p >= 0 && p <= 100 {
			return p, true
		}
	}
	return 0, false
}

// RemoteSize mengembalikan ukuran file remote dalam byte (0 jika gagal/direktori).
func (c *Client) RemoteSize(ctx context.Context, serial, remote string) int64 {
	out, err := c.run(ctx, "-s", serial, "shell", "stat -c %s "+shellQuote(remote))
	if err != nil {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// shellQuote membungkus path dengan kutip tunggal untuk shell device.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// LocalSize mengembalikan ukuran file lokal (0 jika tidak ada/direktori).
func LocalSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return 0
	}
	return fi.Size()
}

// TransferStream menjalankan perintah transfer (pull/push) dengan flag -p dan
// memanggil onProgress setiap kali adb melaporkan persentase.
// Mengembalikan output gabungan dan error.
func (c *Client) TransferStream(ctx context.Context, serial string, total int64, onProgress ProgressFunc, args ...string) (string, error) {
	full := append([]string{"-s", serial}, args...)
	cmd := exec.CommandContext(ctx, c.Path, full...)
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
	// adb bisa mencetak progress dengan \r tanpa newline; split per \r juga.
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
	// Kalau adb tidak mencetak progress (versi lama), set 100% di akhir.
	if lastPct < 100 && onProgress != nil && total > 0 {
		onProgress(total, total)
	}
	return out.String(), nil
}

// PullWithProgress menarik file dengan progress (flag -p), fallback tanpa -p bila gagal.
func (c *Client) PullWithProgress(ctx context.Context, serial, remote, localDir string, onProgress ProgressFunc) (string, error) {
	total := c.RemoteSize(ctx, serial, remote)
	out, err := c.TransferStream(ctx, serial, total, onProgress, "pull", "-p", remote, localDir)
	if err != nil && strings.Contains(strings.ToLower(out+err.Error()), "unknown option") {
		// adb lama belum mendukung -p: jalankan ulang tanpa progress.
		return c.Pull(ctx, serial, remote, localDir)
	}
	if err != nil {
		return out, err
	}
	if strings.Contains(out, "0 files pulled") {
		return out, fmt.Errorf("pull gagal: %s", strings.TrimSpace(out))
	}
	return out, nil
}

// PushWithProgress mengirim file dengan progress (flag -p), fallback tanpa -p bila gagal.
func (c *Client) PushWithProgress(ctx context.Context, serial, local, remote string, onProgress ProgressFunc) (string, error) {
	total := LocalSize(local)
	out, err := c.TransferStream(ctx, serial, total, onProgress, "push", "-p", local, remote)
	if err != nil && strings.Contains(strings.ToLower(out+err.Error()), "unknown option") {
		return c.Push(ctx, serial, local, remote)
	}
	if err != nil {
		return out, err
	}
	if strings.Contains(out, "0 files pushed") {
		return out, fmt.Errorf("push gagal: %s", strings.TrimSpace(out))
	}
	return out, nil
}
