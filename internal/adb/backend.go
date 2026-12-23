// Package adb mengoperasikan perangkat Android lewat binary `adb`.
package adb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Device adalah satu entri dari daftar perangkat ADB.
type Device struct {
	Serial      string `json:"serial"`
	State       string `json:"state"`
	Model       string `json:"model,omitempty"`
	Product     string `json:"product,omitempty"`
	Device      string `json:"device,omitempty"`
	TransportID string `json:"transport_id,omitempty"`
}

func (d Device) Connection() string {
	if strings.Contains(d.Serial, ":") {
		return "tcp"
	}
	return "usb"
}

func (d Device) Online() bool { return d.State == "device" }

// InstallOptions mengatur flag `adb install`.
type InstallOptions struct {
	Replace   bool
	Downgrade bool
	Grant     bool
	Test      bool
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

// Stream adalah aliran output dari perintah ADB (mis. logcat) yang bisa dibaca
// baris per barus dan ditutup ketika selesai.
type Stream interface {
	Read(p []byte) (int, error)
	Close() error
}

// binaryClient adalah implementasi asli menggunakan binary `adb`.
type binaryClient struct {
	path string
}

func newBinaryClient(path string) *binaryClient {
	if path == "" {
		path = os.Getenv("ADB")
	}
	if path == "" {
		path = "adb"
	}
	return &binaryClient{path: path}
}

// Client adalah wrapper operasi ADB menggunakan binary `adb`.
// Metode binaryClient dipromosi sehingga pemanggil bisa langsung memanggil
// c.Devices(), c.Install(), dst.
type Client struct {
	*binaryClient
}

// New membuat Client. path kosong berarti ambil dari env ADB atau "adb".
func New(path string) *Client { return &Client{binaryClient: newBinaryClient(path)} }

// Path mengembalikan path binary adb yang digunakan.
func (c *Client) Path() string { return c.binaryClient.path }

// Close tidak ada yang perlu ditutup pada mode binary.
func (c *Client) Close() error { return nil }

func (c *binaryClient) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, c.path, args...)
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

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
