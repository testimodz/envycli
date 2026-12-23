// Package adb membungkus pemanggilan binary `adb` untuk operasi multi-device.
package adb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Device adalah satu entri dari `adb devices -l`.
type Device struct {
	Serial      string `json:"serial"`
	State       string `json:"state"`
	Model       string `json:"model,omitempty"`
	Product     string `json:"product,omitempty"`
	Device      string `json:"device,omitempty"`
	TransportID string `json:"transport_id,omitempty"`
}

// Connection mengembalikan "tcp" untuk device Wi-Fi ADB dan "usb" untuk sisanya.
func (d Device) Connection() string {
	if strings.Contains(d.Serial, ":") {
		return "tcp"
	}
	return "usb"
}

// Online melaporkan apakah device siap menerima perintah.
func (d Device) Online() bool { return d.State == "device" }

// Client membungkus binary adb.
type Client struct {
	Path string
}

// New membuat Client. path kosong berarti ambil dari env ADB atau "adb".
func New(path string) *Client {
	if path == "" {
		path = os.Getenv("ADB")
	}
	if path == "" {
		path = "adb"
	}
	return &Client{Path: path}
}

// CommandError menyimpan exit code dan output dari perintah adb yang gagal.
type CommandError struct {
	Args     []string
	ExitCode int
	Output   string
	Err      error
}

func (e *CommandError) Error() string {
	out := strings.TrimSpace(e.Output)
	if out == "" {
		return fmt.Sprintf("adb %s: %v", strings.Join(e.Args, " "), e.Err)
	}
	return out
}

func (e *CommandError) Unwrap() error { return e.Err }

// ExitCodeOf mengembalikan exit code dari error adb (0 jika bukan CommandError).
func ExitCodeOf(err error) int {
	var ce *CommandError
	if errors.As(err, &ce) {
		return ce.ExitCode
	}
	if err != nil {
		return 1
	}
	return 0
}

func (c *Client) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, c.Path, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	out := buf.String()
	if err != nil {
		code := 1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, &CommandError{Args: args, ExitCode: code, Output: out, Err: err}
	}
	return out, nil
}

// Devices mem-parsing output `adb devices -l`.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	out, err := c.run(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return ParseDevices(out), nil
}

// ParseDevices mem-parsing output teks dari `adb devices -l`.
func ParseDevices(out string) []Device {
	var devs []Device
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		d := Device{Serial: fields[0], State: fields[1]}
		if d.State == "no" && len(fields) > 2 && fields[2] == "permissions" {
			d.State = "no permissions"
		}
		for _, f := range fields[2:] {
			k, v, ok := strings.Cut(f, ":")
			if !ok {
				continue
			}
			switch k {
			case "model":
				d.Model = v
			case "product":
				d.Product = v
			case "device":
				d.Device = v
			case "transport_id":
				d.TransportID = v
			}
		}
		devs = append(devs, d)
	}
	return devs
}

// GetProp membaca satu system property dari device.
func (c *Client) GetProp(ctx context.Context, serial, prop string) (string, error) {
	out, err := c.run(ctx, "-s", serial, "shell", "getprop", prop)
	return strings.TrimSpace(out), err
}

// InstallOptions mengatur flag `adb install`.
type InstallOptions struct {
	Replace   bool
	Downgrade bool
	Grant     bool
	Test      bool
}

// Install memasang APK ke satu device dan mengembalikan output adb.
func (c *Client) Install(ctx context.Context, serial, apk string, opts InstallOptions) (string, error) {
	args := []string{"-s", serial, "install"}
	if opts.Replace {
		args = append(args, "-r")
	}
	if opts.Downgrade {
		args = append(args, "-d")
	}
	if opts.Grant {
		args = append(args, "-g")
	}
	if opts.Test {
		args = append(args, "-t")
	}
	args = append(args, apk)
	out, err := c.run(ctx, args...)
	if err != nil {
		return out, err
	}
	if !strings.Contains(out, "Success") {
		// adb kadang exit 0 walau gagal (mis. "Failure [INSTALL_FAILED_...]").
		return out, &CommandError{Args: args, ExitCode: 1, Output: strings.TrimSpace(out), Err: errors.New("install gagal")}
	}
	return out, nil
}

// Shell menjalankan perintah shell di satu device. Perintah di-join dengan spasi
// sehingga bisa dipanggil sebagai Shell(ctx, serial, "pm", "list", "packages").
func (c *Client) Shell(ctx context.Context, serial string, command ...string) (string, error) {
	args := append([]string{"-s", serial, "shell"}, strings.Join(command, " "))
	return c.run(ctx, args...)
}

// Pull menarik file/direktori dari device ke lokal.
func (c *Client) Pull(ctx context.Context, serial, remote, local string) (string, error) {
	return c.run(ctx, "-s", serial, "pull", remote, local)
}

// Push mengirim file/direktori dari lokal ke device.
func (c *Client) Push(ctx context.Context, serial, local, remote string) (string, error) {
	return c.run(ctx, "-s", serial, "push", local, remote)
}

// PidOf mencari PID proses milik package di device. Mencoba `pidof` lalu fallback ke `ps -A`.
func (c *Client) PidOf(ctx context.Context, serial, pkg string) ([]int, error) {
	out, err := c.run(ctx, "-s", serial, "shell", "pidof", pkg)
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if pids := parsePIDs(out); len(pids) > 0 {
		return pids, nil
	}
	// Fallback: proses remote/isolated (mis. pkg:service) tidak selalu muncul di pidof.
	out, err = c.run(ctx, "-s", serial, "shell", "ps -A -o PID,NAME")
	if err != nil {
		return nil, err
	}
	return parsePS(out, pkg), nil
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

// StartLogcat menjalankan `adb logcat` streaming. Pemanggil wajib memanggil
// Stop() pada Proses yang dikembalikan setelah selesai membaca Output.
func (c *Client) StartLogcat(ctx context.Context, serial string, extraArgs ...string) (*Stream, error) {
	args := append([]string{"-s", serial, "logcat", "-v", "threadtime"}, extraArgs...)
	cmd := exec.CommandContext(ctx, c.Path, args...)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return nil, err
	}
	// Tutup pipe tulis ketika proses selesai supaya pembaca mendapat EOF.
	go func() {
		_ = cmd.Wait()
		_ = pw.Close()
	}()
	return &Stream{cmd: cmd, reader: pr}, nil
}

// Stream adalah proses logcat yang sedang berjalan.
type Stream struct {
	cmd    *exec.Cmd
	reader *io.PipeReader
}

// Read membaca baris log dari stream.
func (s *Stream) Read(p []byte) (int, error) { return s.reader.Read(p) }

// Close mematikan proses logcat dan menutup pipe.
func (s *Stream) Close() error {
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	return s.reader.Close()
}

// Connect menyambungkan device ADB lewat Wi-Fi.
func (c *Client) Connect(ctx context.Context, addr string) (string, error) {
	return c.run(ctx, "connect", addr)
}

// Disconnect memutus device ADB Wi-Fi. addr kosong memutus semua.
func (c *Client) Disconnect(ctx context.Context, addr string) (string, error) {
	if addr == "" {
		return c.run(ctx, "disconnect")
	}
	return c.run(ctx, "disconnect", addr)
}

// Version mengembalikan versi adb yang terpasang.
func (c *Client) Version(ctx context.Context) (string, error) {
	out, err := c.run(ctx, "version")
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return line, nil
}

// ParseDurationFromMs dipakai untuk mengubah milidetik ke time.Duration.
func ParseDurationFromMs(ms int64) time.Duration { return time.Duration(ms) * time.Millisecond }
