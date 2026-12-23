// Package adb mengoperasikan perangkat Android lewat ADB.
//
// Dua backend tersedia:
//
//	binary — memanggil binary `adb` eksternal (default, sudah matang).
//	direct — ment implementasikan protokol ADB di Go (tanpa perlu install adb),
//	         menggunakan github.com/pgaskin/go-adb. Diaktifkan dengan --adb direct
//	         atau otomatis jika binary `adb` tidak ditemukan di PATH.
//
// Semua operasi diekspor melalui Client di bawah ini, sehingga pemanggil di
// cmd/ tidak perlu tahu backend mana yang dipakai.
package adb

import (
	"context"
	"crypto"
	"errors"
	"fmt"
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

// clientImpl adalah antarmuka operasional ADB yang diimplementasikan oleh
// backend binary maupun direct.
type clientImpl interface {
	Devices(ctx context.Context) ([]Device, error)
	GetProp(ctx context.Context, serial, prop string) (string, error)

	Install(ctx context.Context, serial, apk string, opts InstallOptions) (string, error)
	InstallMultiple(ctx context.Context, serial string, apks []string, opts InstallOptions) (string, error)
	Uninstall(ctx context.Context, serial, pkg string) (string, error)
	Launch(ctx context.Context, serial, pkg string) (string, error)
	Stop(ctx context.Context, serial, pkg string) (string, error)
	Clear(ctx context.Context, serial, pkg string) (string, error)
	ListPackages(ctx context.Context, serial string, thirdParty bool) ([]AppInfo, error)

	Shell(ctx context.Context, serial string, command ...string) (string, error)

	Pull(ctx context.Context, serial, remote, localDir string) (string, error)
	Push(ctx context.Context, serial, local, remote string) (string, error)

	PullWithProgress(ctx context.Context, serial, remote, localDir string, onProgress ProgressFunc) (string, error)
	PushWithProgress(ctx context.Context, serial, local, remote string, onProgress ProgressFunc) (string, error)

	RemoteSize(ctx context.Context, serial, remote string) int64
	LocalSize(path string) int64

	PidOf(ctx context.Context, serial, pkg string) ([]int, error)
	StartLogcat(ctx context.Context, serial string, extraArgs ...string) (Stream, error)

	Connect(ctx context.Context, addr string) (string, error)
	Disconnect(ctx context.Context, addr string) (string, error)
	Pair(ctx context.Context, addr, code string) (string, error)
	Tcpip(ctx context.Context, serial string, port int) (string, error)
	Usb(ctx context.Context, serial string) (string, error)
	IPAddr(ctx context.Context, serial string) string
	Reboot(ctx context.Context, serial, mode string) (string, error)

	Screencap(ctx context.Context, serial, localPath string) (int64, error)
	ScreenRecord(ctx context.Context, serial, remote string, seconds int) (string, error)
	RunLines(ctx context.Context, args []string, onLine func(line string)) (string, error)
	Bugreport(ctx context.Context, serial, dir string, onLine func(line string)) (string, error)

	Version(ctx context.Context) (string, error)
	Close() error
}

// ProgressFunc menerima jumlah byte yang sudah ditransfer (cur) dan total (0 = tidak diketahui).
type ProgressFunc func(cur, total int64)

// Client adalah antarmuka operasi ADB yang diimplementasikan oleh backend
// binary maupun direct. Pengguna pakai *Client ini, tidak perlu tahu backend mana.
type Client struct {
	be   clientImpl
	path string
}

// New membuat Client. path=="direct" (atau kosong dan adb tidak ada di PATH)
// memilih backend direct protocol; selainnya backend binary `adb`.
func New(path string) *Client {
	c := &Client{}
	if path == "direct" || (path == "" && lookExecutable("adb") == "") {
		c.be = newDirectClient(nil) // kunci akan dimuat saat diperlukan
		c.path = "direct"
	} else {
		c.be = newBinaryClient(path)
		c.path = path
	}
	return c
}

// lookExecutable mencari nama executable di PATH.
func lookExecutable(name string) string {
	if _, err := exec.LookPath(name); err == nil {
		return name
	}
	return ""
}

// SetKey mengatur kunci ADB (RSA) untuk autentikasi direct mode. Jika nil,
// kunci default dari ~/.android/adbkey akan dimuat lazily.
func (c *Client) SetKey(key crypto.Signer) {
	if dc, ok := c.be.(*directClient); ok {
		dc.key = key
	}
}

// Close menutup seluruh transport direct mode yang masih terbuka.
// Pada binary mode tidak ada yang perlu ditutup.
func (c *Client) Close() error {
	if c.be == nil {
		return nil
	}
	return c.be.Close()
}

// Delegasi setiap method ke backend yang aktif.

func (c *Client) Devices(ctx context.Context) ([]Device, error)        { return c.be.Devices(ctx) }
func (c *Client) GetProp(ctx context.Context, serial, prop string) (string, error) {
	return c.be.GetProp(ctx, serial, prop)
}
func (c *Client) Install(ctx context.Context, serial, apk string, opts InstallOptions) (string, error) {
	return c.be.Install(ctx, serial, apk, opts)
}
func (c *Client) InstallMultiple(ctx context.Context, serial string, apks []string, opts InstallOptions) (string, error) {
	return c.be.InstallMultiple(ctx, serial, apks, opts)
}
func (c *Client) Uninstall(ctx context.Context, serial, pkg string) (string, error) {
	return c.be.Uninstall(ctx, serial, pkg)
}
func (c *Client) Launch(ctx context.Context, serial, pkg string) (string, error) {
	return c.be.Launch(ctx, serial, pkg)
}
func (c *Client) Stop(ctx context.Context, serial, pkg string) (string, error) {
	return c.be.Stop(ctx, serial, pkg)
}
func (c *Client) Clear(ctx context.Context, serial, pkg string) (string, error) {
	return c.be.Clear(ctx, serial, pkg)
}
func (c *Client) ListPackages(ctx context.Context, serial string, thirdParty bool) ([]AppInfo, error) {
	return c.be.ListPackages(ctx, serial, thirdParty)
}
func (c *Client) Shell(ctx context.Context, serial string, command ...string) (string, error) {
	return c.be.Shell(ctx, serial, command...)
}
func (c *Client) Pull(ctx context.Context, serial, remote, localDir string) (string, error) {
	return c.be.Pull(ctx, serial, remote, localDir)
}
func (c *Client) Push(ctx context.Context, serial, local, remote string) (string, error) {
	return c.be.Push(ctx, serial, local, remote)
}
func (c *Client) PullWithProgress(ctx context.Context, serial, remote, localDir string, onProgress ProgressFunc) (string, error) {
	return c.be.PullWithProgress(ctx, serial, remote, localDir, onProgress)
}
func (c *Client) PushWithProgress(ctx context.Context, serial, local, remote string, onProgress ProgressFunc) (string, error) {
	return c.be.PushWithProgress(ctx, serial, local, remote, onProgress)
}
func (c *Client) RemoteSize(ctx context.Context, serial, remote string) int64 {
	return c.be.RemoteSize(ctx, serial, remote)
}
func (c *Client) LocalSize(path string) int64 {
	return c.be.LocalSize(path)
}
func (c *Client) PidOf(ctx context.Context, serial, pkg string) ([]int, error) {
	return c.be.PidOf(ctx, serial, pkg)
}
func (c *Client) StartLogcat(ctx context.Context, serial string, extraArgs ...string) (Stream, error) {
	return c.be.StartLogcat(ctx, serial, extraArgs...)
}
func (c *Client) Connect(ctx context.Context, addr string) (string, error) {
	return c.be.Connect(ctx, addr)
}
func (c *Client) Disconnect(ctx context.Context, addr string) (string, error) {
	return c.be.Disconnect(ctx, addr)
}
func (c *Client) Pair(ctx context.Context, addr, code string) (string, error) {
	return c.be.Pair(ctx, addr, code)
}
func (c *Client) Tcpip(ctx context.Context, serial string, port int) (string, error) {
	return c.be.Tcpip(ctx, serial, port)
}
func (c *Client) Usb(ctx context.Context, serial string) (string, error) {
	return c.be.Usb(ctx, serial)
}
func (c *Client) IPAddr(ctx context.Context, serial string) string {
	return c.be.IPAddr(ctx, serial)
}
func (c *Client) Reboot(ctx context.Context, serial, mode string) (string, error) {
	return c.be.Reboot(ctx, serial, mode)
}
func (c *Client) Screencap(ctx context.Context, serial, localPath string) (int64, error) {
	return c.be.Screencap(ctx, serial, localPath)
}
func (c *Client) ScreenRecord(ctx context.Context, serial, remote string, seconds int) (string, error) {
	return c.be.ScreenRecord(ctx, serial, remote, seconds)
}
func (c *Client) RunLines(ctx context.Context, args []string, onLine func(line string)) (string, error) {
	return c.be.RunLines(ctx, args, onLine)
}
func (c *Client) Bugreport(ctx context.Context, serial, dir string, onLine func(line string)) (string, error) {
	return c.be.Bugreport(ctx, serial, dir, onLine)
}
func (c *Client) Version(ctx context.Context) (string, error) {
	return c.be.Version(ctx)
}

