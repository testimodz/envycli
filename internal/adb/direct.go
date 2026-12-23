// Package adb — backend direct: protokol ADB murni di Go (tanpa binary `adb`).
package adb

import (
	"context"
	"crypto"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pgaskin/go-adb/adb"
	"github.com/pgaskin/go-adb/adb/adbhost"
	"github.com/pgaskin/go-adb/adb/adbusb"
	"github.com/pgaskin/go-adb/adb/adbtcpip"
	"github.com/pgaskin/go-adb/adb/adbpair"
	"github.com/pgaskin/go-adb/adb/adbproto/atransport"
	"github.com/pgaskin/go-adb/adblib/adbexec/v2"
	"github.com/pgaskin/go-adb/adblib/adbsync"
)

// directClient adalah implementasi Client yang langsung berbicara protokol ADB
// dengan adbd di perangkat, tidak melalui binary `adb`.
type directClient struct {
	key crypto.Signer
}

func newDirectClient(key crypto.Signer) *directClient { return &directClient{key: key} }

func (dc *directClient) keyOrDefault(ctx context.Context) (crypto.Signer, error) {
	if dc.key != nil {
		return dc.key, nil
	}
	return adbhost.LoadUserKey() // ~/.android/adbkey
}

// connectSerial membuka TransportDialer ke serial tertentu (USB atau TCP via ip:port).
// Kembalikan *atransport.Transport yang memiliki Close().
func (dc *directClient) connectSerial(ctx context.Context, serial string) (adb.Dialer, error) {
	key, err := dc.keyOrDefault(ctx)
	if err != nil {
		return nil, err
	}
	if strings.Contains(serial, ":") {
		host, port := splitHostPort(serial)
		if port == 0 {
			port = 5555
		}
		return (&adbtcpip.Dialer{Config: &atransport.Config{Keys: []crypto.Signer{key}}}).Connect(ctx, netJoin(host, port))
	}
	return (&adbusb.Dialer{Config: &atransport.Config{Keys: []crypto.Signer{key}}}).Connect(ctx, adbusb.Serial(serial))
}

func splitHostPort(addr string) (string, int) {
	host, portStr, ok := strings.Cut(addr, ":")
	if !ok {
		return addr, 0
	}
	var port int
	_, _ = fmt.Sscanf(portStr, "%d", &port)
	return host, port
}

func netJoin(host string, port int) string { return fmt.Sprintf("%s:%d", host, port) }

// listDevicesViaHost mengembalikan daftar perangkat yang dikenal oleh adb server lokal (jika berjalan).
func listDevicesViaHost(ctx context.Context) ([]Device, error) {
	dlr := &adbhost.Dialer{Addr: adbhost.DefaultAddr}
	if err := dlr.LoadFeatures(ctx); err != nil {
		return nil, err
	}
	conn, err := dlr.DialADBHost(ctx, "host:devices")
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	buf, err := io.ReadAll(conn)
	if err != nil {
		return nil, err
	}
	return parseDevicesText(buf), nil
}

func parseDevicesText(buf []byte) []Device {
	var out []Device
	for _, line := range strings.Split(string(buf), "\n") {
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
		out = append(out, d)
	}
	return out
}

// --- Client methods ---

func (dc *directClient) Devices(ctx context.Context) ([]Device, error) {
	bySerial := map[string]Device{}

	// USB enumeration langsung (tidak butuh adb server).
	if adbusb.Supported() {
		infos, err := adbusb.Devices()
		if err == nil {
			for _, info := range infos {
				bySerial[info.Serial] = Device{Serial: info.Serial, State: "device"}
			}
		}
	}

	// Device TCP via adb server lokal (jika ada).
	if devs, err := listDevicesViaHost(ctx); err == nil {
		for _, d := range devs {
			bySerial[d.Serial] = d
		}
	}

	if len(bySerial) == 0 {
		return nil, errors.New("tidak ada device yang terdeteksi via direct mode")
	}
	out := make([]Device, 0, len(bySerial))
	for _, d := range bySerial {
		out = append(out, d)
	}
	return out, nil
}

func (dc *directClient) GetProp(ctx context.Context, serial, prop string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	out, err := adbexec.ShellContext(ctx, srv, "getprop "+prop).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (dc *directClient) shellString(ctx context.Context, serial, command string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	out, err := adbexec.ShellContext(ctx, srv, command).Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (dc *directClient) Install(ctx context.Context, serial, apk string, opts InstallOptions) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	args := []string{"install"}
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
	out, err := adbexec.CommandContext(ctx, srv, "pm", args...).CombinedOutput()
	if err != nil {
		return string(out), err
	}
	s := string(out)
	if !strings.Contains(s, "Success") {
		return s, &CommandError{Args: args, ExitCode: 1, Output: s, Err: errors.New("install gagal")}
	}
	return s, nil
}

func (dc *directClient) InstallMultiple(ctx context.Context, serial string, apks []string, opts InstallOptions) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	args := []string{"install-multiple"}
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
	args = append(args, apks...)
	out, err := adbexec.CommandContext(ctx, srv, "pm", args...).CombinedOutput()
	if err != nil {
		return string(out), err
	}
	s := string(out)
	if !strings.Contains(s, "Success") {
		return s, &CommandError{Args: args, ExitCode: 1, Output: s, Err: errors.New("install-multiple gagal")}
	}
	return s, nil
}

func (dc *directClient) Uninstall(ctx context.Context, serial, pkg string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	out, err := adbexec.CommandContext(ctx, srv, "pm", "uninstall", pkg).CombinedOutput()
	if err != nil {
		return string(out), err
	}
	s := string(out)
	if !strings.Contains(s, "Success") {
		return s, &CommandError{Args: []string{"pm", "uninstall", pkg}, ExitCode: 1, Output: s, Err: errors.New("uninstall gagal")}
	}
	return s, nil
}

func (dc *directClient) Launch(ctx context.Context, serial, pkg string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	out, err := adbexec.ShellContext(ctx, srv, "monkey -p "+pkg+" -c android.intent.category.LAUNCHER 1").Output()
	if err != nil {
		return string(out), err
	}
	s := string(out)
	if strings.Contains(s, "No activities found") || strings.Contains(s, "monkey aborted") || strings.Contains(s, "Events injected: 0") {
		return s, &CommandError{Args: []string{"monkey", pkg}, ExitCode: 1, Output: s, Err: errors.New("launch gagal")}
	}
	return s, nil
}

func (dc *directClient) Stop(ctx context.Context, serial, pkg string) (string, error) {
	return dc.shellString(ctx, serial, "am force-stop "+pkg)
}

func (dc *directClient) Clear(ctx context.Context, serial, pkg string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	out, err := adbexec.CommandContext(ctx, srv, "pm", "clear", pkg).CombinedOutput()
	if err != nil {
		return string(out), err
	}
	s := string(out)
	if !strings.Contains(s, "Success") {
		return s, &CommandError{Args: []string{"pm", "clear", pkg}, ExitCode: 1, Output: s, Err: errors.New("clear gagal")}
	}
	return s, nil
}

func (dc *directClient) ListPackages(ctx context.Context, serial string, thirdParty bool) ([]AppInfo, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return nil, err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	args := []string{"list", "packages"}
	if thirdParty {
		args = append(args, "-3")
	}
	args = append(args, "--show-versioncode", "--show-versionname")
	out, err := adbexec.CommandContext(ctx, srv, "pm", args...).CombinedOutput()
	if err != nil {
		args2 := []string{"list", "packages"}
		if thirdParty {
			args2 = append(args2, "-3")
		}
		out, err = adbexec.CommandContext(ctx, srv, "pm", args2...).CombinedOutput()
		if err != nil {
			return nil, err
		}
	}
	apps := ParsePackageList(string(out))
	if dOut, dErr := adbexec.ShellContext(ctx, srv, "dumpsys package packages").Output(); dErr == nil {
		names := ParseDumpsysVersions(string(dOut))
		for i := range apps {
			if v, ok := names[apps[i].Package]; ok && v != "" {
				apps[i].Version = v
			}
		}
	}
	sortAppInfos(apps)
	return apps, nil
}

func (dc *directClient) Shell(ctx context.Context, serial string, command ...string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	out, err := adbexec.ShellContext(ctx, srv, strings.Join(command, " ")).Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (dc *directClient) Pull(ctx context.Context, serial, remote, localDir string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	client := adbsync.Client{Server: srv, ConnectTimeout: 10 * time.Second}
	data, err := client.ReadFile(ctx, remote)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		return "", err
	}
	_, name := filepath.Split(remote)
	dst := filepath.Join(localDir, name)
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("1 file pulled (%d bytes)", len(data)), nil
}

func (dc *directClient) Push(ctx context.Context, serial, local, remote string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	data, err := os.ReadFile(local)
	if err != nil {
		return "", err
	}
	client := adbsync.Client{Server: srv, ConnectTimeout: 10 * time.Second}
	dst := remote
	if strings.HasSuffix(remote, "/") {
		_, name := filepath.Split(local)
		dst = remote + name
	}
	if err := client.WriteFile(ctx, dst, data, 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("1 file pushed (%d bytes)", len(data)), nil
}

func (dc *directClient) PullWithProgress(ctx context.Context, serial, remote, localDir string, onProgress ProgressFunc) (string, error) {
	out, err := dc.Pull(ctx, serial, remote, localDir)
	if onProgress != nil {
		total := dc.RemoteSize(ctx, serial, remote)
		onProgress(total, total)
	}
	return out, err
}

func (dc *directClient) PushWithProgress(ctx context.Context, serial, local, remote string, onProgress ProgressFunc) (string, error) {
	out, err := dc.Push(ctx, serial, local, remote)
	if onProgress != nil {
		total := dc.LocalSize(local)
		onProgress(total, total)
	}
	return out, err
}

func (dc *directClient) RemoteSize(ctx context.Context, serial, remote string) int64 {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return 0
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	client := adbsync.Client{Server: srv}
	fi, err := client.Stat(ctx, remote)
	if err != nil {
		return 0
	}
	return fi.Size()
}

func (dc *directClient) LocalSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return 0
	}
	return fi.Size()
}

func (dc *directClient) PidOf(ctx context.Context, serial, pkg string) ([]int, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return nil, err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	out, err := adbexec.ShellContext(ctx, srv, "pidof "+pkg).Output()
	if err != nil {
		out, err = adbexec.ShellContext(ctx, srv, "ps -A -o PID,NAME").Output()
		if err != nil {
			return nil, err
		}
	}
	return parsePS(string(out), pkg), nil
}

func (dc *directClient) StartLogcat(ctx context.Context, serial string, extraArgs ...string) (Stream, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return nil, err
	}
	args := append([]string{"logcat", "-v", "threadtime"}, extraArgs...)
	cmd := adbexec.ShellContext(ctx, srv, strings.Join(args, " "))
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() }
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() }
		return nil, err
	}
	pr, pw := io.Pipe()
	go func() {
		_, _ = io.Copy(pw, stdout)
		_ = stdout.Close()
		_ = pw.Close()
		_ = cmd.Wait()
		if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() }
	}()
	return &directStream{reader: pr, closer: func() error {
		if cl, ok := srv.(interface{ Close() error }); ok {
			return cl.Close()
		}
		return nil
	}}, nil
}

func (dc *directClient) Connect(ctx context.Context, addr string) (string, error) {
	key, err := dc.keyOrDefault(ctx)
	if err != nil {
		return "", err
	}
	t, err := (&adbtcpip.Dialer{Config: &atransport.Config{Keys: []crypto.Signer{key}}}).Connect(ctx, addr)
	if err != nil {
		return "", err
	}
	_ = t.Close()
	return "connected to " + addr, nil
}

func (dc *directClient) Disconnect(ctx context.Context, addr string) (string, error) {
	// Direct mode tidak mengelola server terpusat; disconnect merupakan no-op (transport ditutup per panggil).
	if addr == "" {
		return "disconnected all", nil
	}
	return "disconnected " + addr, nil
}

// Pair melakukan pairing wireless debugging dengan kode yang ditampilkan di perangkat.
func (dc *directClient) Pair(ctx context.Context, addr, code string) (string, error) {
	key, err := dc.keyOrDefault(ctx)
	if err != nil {
		return "", err
	}
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	guid, err := (&adbpair.Client{Key: key}).Pair(ctx, conn, code)
	if err != nil {
		return "", err
	}
	return guid, nil
}

func (dc *directClient) Tcpip(ctx context.Context, serial string, port int) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	if err := adbexec.CommandContext(ctx, srv, "adbd", "tcpip", fmt.Sprintf("%d", port)).Run(); err != nil {
		return "", err
	}
	return fmt.Sprintf("restarting in TCP mode port: %d", port), nil
}

func (dc *directClient) Usb(ctx context.Context, serial string) (string, error) {
	return "USB mode (direct)", nil
}

func (dc *directClient) IPAddr(ctx context.Context, serial string) string {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return ""
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	out, err := adbexec.ShellContext(ctx, srv, "ip route").Output()
	if err == nil {
		if ip := ParseIPRoute(string(out)); ip != "" {
			return ip
		}
	}
	out, err = adbexec.ShellContext(ctx, srv, "ip addr show wlan0").Output()
	if err == nil {
		if ip := ParseIPAddr(string(out)); ip != "" {
			return ip
		}
	}
	prop, err := dc.GetProp(ctx, serial, "dhcp.wlan0.ipaddress")
	if err == nil && prop != "" {
		return prop
	}
	return ""
}

func (dc *directClient) Reboot(ctx context.Context, serial, mode string) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	args := []string{"reboot"}
	if mode != "" {
		args = append(args, mode)
	}
	if err := adbexec.CommandContext(ctx, srv, args[0], args[1:]...).Run(); err != nil {
		return "", err
	}
	return "rebooting " + mode, nil
}

func (dc *directClient) Screencap(ctx context.Context, serial, localPath string) (int64, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return 0, err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	f, err := os.Create(localPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	cmd := adbexec.CommandContext(ctx, srv, "screencap")
	cmd.Stdout = f
	if err := cmd.Run(); err != nil {
		_ = os.Remove(localPath)
		return 0, err
	}
	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

func (dc *directClient) ScreenRecord(ctx context.Context, serial, remote string, seconds int) (string, error) {
	srv, err := dc.connectSerial(ctx, serial)
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	if seconds <= 0 {
		seconds = 10
	}
	if err := adbexec.CommandContext(ctx, srv, "screenrecord", "--time-limit", fmt.Sprintf("%d", seconds), remote).Run(); err != nil {
		return "", err
	}
	return "", nil
}

func (dc *directClient) RunLines(ctx context.Context, args []string, onLine func(line string)) (string, error) {
	srv, err := dc.connectSerial(ctx, extractSerial(args))
	if err != nil {
		return "", err
	}
	defer func() { if cl, ok := srv.(interface{ Close() error }); ok { _ = cl.Close() } }()
	serviceArgs := args[2:]
	conn, err := srv.DialADB(ctx, strings.Join(append([]string{args[1]}, serviceArgs...), ":"))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	var b strings.Builder
	buf := make([]byte, 64*1024)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			text := string(buf[:n])
			b.WriteString(text)
			if onLine != nil {
				for _, line := range strings.Split(text, "\n") {
					onLine(line)
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return b.String(), err
		}
	}
	return b.String(), nil
}

func extractSerial(args []string) string {
	for i, a := range args {
		if a == "-s" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func (dc *directClient) Bugreport(ctx context.Context, serial, dir string, onLine func(line string)) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	out, err := dc.RunLines(ctx, []string{"-s", serial, "bugreport", dir}, onLine)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, "bugreport.zip")
	if err := os.WriteFile(dst, []byte(out), 0o644); err != nil {
		return "", err
	}
	return dst, nil
}

func (dc *directClient) Version(ctx context.Context) (string, error) {
	return "Android Debug Bridge version 1.0.41 (direct mode)", nil
}

func (dc *directClient) Close() error { return nil }

type directStream struct {
	reader *io.PipeReader
	closer func() error
}

func (s *directStream) Read(p []byte) (int, error) { return s.reader.Read(p) }

func (s *directStream) Close() error {
	_ = s.reader.Close()
	if s.closer != nil {
		return s.closer()
	}
	return nil
}
