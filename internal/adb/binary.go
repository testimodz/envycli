package adb

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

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

// --- Parser yang dipakai kedua backend ---

var (
	pkgLineRe        = regexp.MustCompile(`^package:([^\s]+)(?:\s+versionCode:(\d+))?(?:\s+versionName:(\S+))?`)
	dumpsysPkgRe     = regexp.MustCompile(`^\s*Package \[([^\]]+)\]`)
	dumpsysVersionRe = regexp.MustCompile(`^\s*versionName=(\S+)`)
)

// AppInfo adalah satu package terinstal beserta versinya.
type AppInfo struct {
	Package string `json:"package"`
	Version string `json:"version,omitempty"`
}

// ParsePackageList mem-parsing output `pm list packages [--show-versioncode --show-versionname]`.
func ParsePackageList(out string) []AppInfo {
	seen := map[string]bool{}
	var apps []AppInfo
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		m := pkgLineRe.FindStringSubmatch(line)
		if m == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		ver := m[3]
		if ver == "" {
			ver = m[2]
		}
		apps = append(apps, AppInfo{Package: m[1], Version: ver})
	}
	return apps
}

// ParseDumpsysVersions mem-parsing output `dumpsys package packages` menjadi map package→versionName.
func ParseDumpsysVersions(out string) map[string]string {
	versions := map[string]string{}
	current := ""
	for _, line := range strings.Split(out, "\n") {
		if m := dumpsysPkgRe.FindStringSubmatch(line); m != nil {
			current = m[1]
			continue
		}
		if current != "" {
			if m := dumpsysVersionRe.FindStringSubmatch(line); m != nil {
				versions[current] = m[1]
				current = ""
			}
		}
	}
	return versions
}

var (
	bracketPct = regexp.MustCompile(`\[\s*(\d{1,3})%\]\s*(.*)`)
	colonPct   = regexp.MustCompile(`^(.*?):\s*(\d{1,3})%\s*$`)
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

var (
	ipRouteSrcRe = regexp.MustCompile(`\bsrc\s+(\d{1,3}(?:\.\d{1,3}){3})`)
	ipAddrRe     = regexp.MustCompile(`\binet\s+(\d{1,3}(?:\.\d{1,3}){3})/`)
)

// ParseIPRoute mengambil IP sumber dari output `ip route`.
func ParseIPRoute(out string) string {
	if m := ipRouteSrcRe.FindStringSubmatch(out); m != nil && !strings.HasPrefix(m[1], "127.") {
		return m[1]
	}
	return ""
}

// ParseIPAddr mengambil IPv4 pertama dari output `ip addr`.
func ParseIPAddr(out string) string {
	for _, m := range ipAddrRe.FindAllStringSubmatch(out, -1) {
		if !strings.HasPrefix(m[1], "127.") {
			return m[1]
		}
	}
	return ""
}

// ParseWmSize mem-parsing output `wm size` (Override menang atas Physical).
func ParseWmSize(out string) string {
	var physical, override string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Physical size:") {
			physical = strings.TrimSpace(strings.TrimPrefix(line, "Physical size:"))
		}
		if strings.HasPrefix(line, "Override size:") {
			override = strings.TrimSpace(strings.TrimPrefix(line, "Override size:"))
		}
	}
	if override != "" {
		return override
	}
	return physical
}

// Battery adalah ringkasan `dumpsys battery`.
type Battery struct {
	Level       int     `json:"level"`
	Status      string  `json:"status"`
	Temperature float64 `json:"temperature_c"`
}

// ParseBattery mem-parsing output `dumpsys battery`.
func ParseBattery(out string) Battery {
	b := Battery{Level: -1}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "level":
			if n, err := strconv.Atoi(v); err == nil {
				b.Level = n
			}
		case "status":
			b.Status = map[string]string{
				"1": "unknown", "2": "charging", "3": "discharging", "4": "not charging", "5": "full",
			}[v]
		case "temperature":
			if n, err := strconv.Atoi(v); err == nil {
				b.Temperature = float64(n) / 10
			}
		}
	}
	return b
}

// Storage adalah ringkasan `df -k /data`.
type Storage struct {
	Total int64 `json:"total_bytes"`
	Avail int64 `json:"avail_bytes"`
}

// ParseDF mem-parsing output `df -k /data`.
func ParseDF(out string) Storage {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		f := strings.Fields(lines[i])
		if len(f) < 4 {
			continue
		}
		total, err1 := strconv.ParseInt(f[1], 10, 64)
		avail, err2 := strconv.ParseInt(f[3], 10, 64)
		if err1 == nil && err2 == nil {
			return Storage{Total: total * 1024, Avail: avail * 1024}
		}
	}
	return Storage{}
}

// ProgressFunc menerima jumlah byte yang sudah ditransfer (cur) dan total (0 = tidak diketahui).
type ProgressFunc func(cur, total int64)

// --- binaryClient methods (mengoperasikan binary `adb`) ---

func (c *binaryClient) Devices(ctx context.Context) ([]Device, error) {
	out, err := c.run(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return ParseDevices(out), nil
}

func (c *binaryClient) GetProp(ctx context.Context, serial, prop string) (string, error) {
	out, err := c.run(ctx, "-s", serial, "shell", "getprop", prop)
	return strings.TrimSpace(out), err
}

func (c *binaryClient) Install(ctx context.Context, serial, apk string, opts InstallOptions) (string, error) {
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
		return out, &CommandError{Args: args, ExitCode: 1, Output: strings.TrimSpace(out), Err: errors.New("install gagal")}
	}
	return out, nil
}

func (c *binaryClient) InstallMultiple(ctx context.Context, serial string, apks []string, opts InstallOptions) (string, error) {
	args := []string{"-s", serial, "install-multiple"}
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
	out, err := c.run(ctx, args...)
	if err != nil {
		return out, err
	}
	if !strings.Contains(out, "Success") {
		return out, &CommandError{Args: args, ExitCode: 1, Output: strings.TrimSpace(out), Err: errors.New("install-multiple gagal")}
	}
	return out, nil
}

func (c *binaryClient) Uninstall(ctx context.Context, serial, pkg string) (string, error) {
	args := []string{"-s", serial, "uninstall", pkg}
	out, err := c.run(ctx, args...)
	if err != nil {
		return out, err
	}
	if !strings.Contains(out, "Success") {
		return out, &CommandError{Args: args, ExitCode: 1, Output: strings.TrimSpace(out), Err: errors.New("uninstall gagal")}
	}
	return out, nil
}

func (c *binaryClient) Launch(ctx context.Context, serial, pkg string) (string, error) {
	args := []string{"-s", serial, "shell", "monkey -p " + pkg + " -c android.intent.category.LAUNCHER 1"}
	out, err := c.run(ctx, args...)
	if err != nil {
		return out, err
	}
	if strings.Contains(out, "No activities found") || strings.Contains(out, "monkey aborted") || strings.Contains(out, "Events injected: 0") {
		return out, &CommandError{Args: args, ExitCode: 1, Output: strings.TrimSpace(out), Err: errors.New("launch gagal")}
	}
	return out, nil
}

func (c *binaryClient) Stop(ctx context.Context, serial, pkg string) (string, error) {
	return c.Shell(ctx, serial, "am force-stop "+pkg)
}

func (c *binaryClient) Clear(ctx context.Context, serial, pkg string) (string, error) {
	args := []string{"-s", serial, "shell", "pm clear " + pkg}
	out, err := c.run(ctx, args...)
	if err != nil {
		return out, err
	}
	if !strings.Contains(out, "Success") {
		return out, &CommandError{Args: args, ExitCode: 1, Output: strings.TrimSpace(out), Err: errors.New("clear gagal")}
	}
	return out, nil
}

func (c *binaryClient) ListPackages(ctx context.Context, serial string, thirdParty bool) ([]AppInfo, error) {
	cmd := "pm list packages"
	if thirdParty {
		cmd += " -3"
	}
	cmd += " --show-versioncode --show-versionname"
	out, err := c.Shell(ctx, serial, cmd)
	if err != nil {
		cmd = "pm list packages"
		if thirdParty {
			cmd += " -3"
		}
		out, err = c.Shell(ctx, serial, cmd)
		if err != nil {
			return nil, err
		}
	}
	apps := ParsePackageList(out)
	if dOut, dErr := c.Shell(ctx, serial, "dumpsys package packages"); dErr == nil {
		names := ParseDumpsysVersions(dOut)
		for i := range apps {
			if v, ok := names[apps[i].Package]; ok && v != "" {
				apps[i].Version = v
			}
		}
	}
	sortAppInfos(apps)
	return apps, nil
}

func (c *binaryClient) Shell(ctx context.Context, serial string, command ...string) (string, error) {
	args := append([]string{"-s", serial, "shell"}, strings.Join(command, " "))
	return c.run(ctx, args...)
}

func (c *binaryClient) Pull(ctx context.Context, serial, remote, localDir string) (string, error) {
	return c.run(ctx, "-s", serial, "pull", remote, localDir)
}

func (c *binaryClient) Push(ctx context.Context, serial, local, remote string) (string, error) {
	return c.run(ctx, "-s", serial, "push", local, remote)
}

func (c *binaryClient) PullWithProgress(ctx context.Context, serial, remote, localDir string, onProgress ProgressFunc) (string, error) {
	total := c.RemoteSize(ctx, serial, remote)
	out, err := c.TransferStream(ctx, serial, total, onProgress, "pull", "-p", remote, localDir)
	if err != nil && strings.Contains(strings.ToLower(out+err.Error()), "unknown option") {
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

func (c *binaryClient) PushWithProgress(ctx context.Context, serial, local, remote string, onProgress ProgressFunc) (string, error) {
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

func (c *binaryClient) RemoteSize(ctx context.Context, serial, remote string) int64 {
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

func LocalSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return 0
	}
	return fi.Size()
}

func (c *binaryClient) PidOf(ctx context.Context, serial, pkg string) ([]int, error) {
	out, err := c.run(ctx, "-s", serial, "shell", "pidof", pkg)
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if pids := parsePIDs(out); len(pids) > 0 {
		return pids, nil
	}
	out, err = c.run(ctx, "-s", serial, "shell", "ps -A -o PID,NAME")
	if err != nil {
		return nil, err
	}
	return parsePS(out, pkg), nil
}

func (c *binaryClient) StartLogcat(ctx context.Context, serial string, extraArgs ...string) (Stream, error) {
	args := append([]string{"-s", serial, "logcat", "-v", "threadtime"}, extraArgs...)
	cmd := exec.CommandContext(ctx, c.path, args...)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return nil, err
	}
	go func() {
		_ = cmd.Wait()
		_ = pw.Close()
	}()
	return &binaryStream{cmd: cmd, reader: pr}, nil
}

var tcpPorts = []int{5555, 5556, 5557, 5558, 5559}

func (c *binaryClient) Connect(ctx context.Context, addr string) (string, error) {
	// Coba alamat asli dulu.
	out, err := c.run(ctx, "connect", addr)
	if err == nil {
		return out, nil
	}

	// Jika gagal, coba port fallback (port ADB Wi-Fi bisa berubah setelah reboot).
	host, _, _ := strings.Cut(addr, ":")
	for _, port := range tcpPorts {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		alt := net.JoinHostPort(host, fmt.Sprint(port))
		if alt == addr {
			continue
		}
		out, err = c.run(ctx, "connect", alt)
		if err == nil {
			return "connected to " + alt + " (port berganti)", nil
		}
	}
	return "", err
}

func (c *binaryClient) Disconnect(ctx context.Context, addr string) (string, error) {
	if addr == "" {
		return c.run(ctx, "disconnect")
	}
	return c.run(ctx, "disconnect", addr)
}

func (c *binaryClient) Tcpip(ctx context.Context, serial string, port int) (string, error) {
	return c.run(ctx, "-s", serial, "tcpip", strconv.Itoa(port))
}

func (c *binaryClient) Usb(ctx context.Context, serial string) (string, error) {
	return c.run(ctx, "-s", serial, "usb")
}

func (c *binaryClient) IPAddr(ctx context.Context, serial string) string {
	if out, err := c.Shell(ctx, serial, "ip route"); err == nil {
		if ip := ParseIPRoute(out); ip != "" {
			return ip
		}
	}
	if out, err := c.Shell(ctx, serial, "ip addr show wlan0"); err == nil {
		if ip := ParseIPAddr(out); ip != "" {
			return ip
		}
	}
	if out, err := c.GetProp(ctx, serial, "dhcp.wlan0.ipaddress"); err == nil && out != "" {
		return out
	}
	return ""
}

func (c *binaryClient) Reboot(ctx context.Context, serial, mode string) (string, error) {
	args := []string{"-s", serial, "reboot"}
	if mode != "" {
		args = append(args, mode)
	}
	return c.run(ctx, args...)
}

func (c *binaryClient) Screencap(ctx context.Context, serial, localPath string) (int64, error) {
	f, err := os.Create(localPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	cmd := exec.CommandContext(ctx, c.path, "-s", serial, "exec-out", "screencap", "-p")
	cmd.Stdout = f
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(localPath)
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return 0, &CommandError{Args: []string{"-s", serial, "exec-out", "screencap", "-p"}, ExitCode: 1, Output: msg, Err: err}
	}
	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if fi.Size() == 0 {
		_ = os.Remove(localPath)
		return 0, fmt.Errorf("screencap menghasilkan file kosong")
	}
	return fi.Size(), nil
}

func (c *binaryClient) ScreenRecord(ctx context.Context, serial, remote string, seconds int) (string, error) {
	if seconds <= 0 {
		seconds = 10
	}
	args := []string{"-s", serial, "shell", fmt.Sprintf("screenrecord --time-limit %d %s", seconds, remote)}
	out, err := c.run(ctx, args...)
	if err != nil {
		if ctx.Err() == nil && strings.TrimSpace(out) == "" {
			return out, err
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
	}
	return out, nil
}

func (c *binaryClient) RunLines(ctx context.Context, args []string, onLine func(line string)) (string, error) {
	cmd := exec.CommandContext(ctx, c.path, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		return "", err
	}
	var out strings.Builder
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		out.WriteString(line)
		out.WriteString("\n")
		if onLine != nil {
			onLine(line)
		}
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
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		return out.String(), &CommandError{Args: args, ExitCode: code, Output: msg, Err: waitErr}
	}
	return out.String(), nil
}

func (c *binaryClient) Bugreport(ctx context.Context, serial, dir string, onLine func(line string)) (string, error) {
	return c.RunLines(ctx, []string{"-s", serial, "bugreport", dir}, onLine)
}

func (c *binaryClient) Version(ctx context.Context) (string, error) {
	out, err := c.run(ctx, "version")
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return line, nil
}

// Input mengirim input event ke device (tap, swipe, text, keycode).
func (c *binaryClient) Input(ctx context.Context, serial, action string, args ...string) (string, error) {
	cmdArgs := []string{"-s", serial, "shell", "input", action}
	cmdArgs = append(cmdArgs, args...)
	return c.run(ctx, cmdArgs...)
}

// Perm mengatur izin runtime package (grant, revoke, list).
func (c *binaryClient) Perm(ctx context.Context, serial, subcmd, pkg, perm string) (string, error) {
	args := []string{"-s", serial, "shell", "pm", subcmd}
	if subcmd == "grant" || subcmd == "revoke" {
		args = append(args, pkg, perm)
	} else if subcmd == "list" {
		if pkg == "" {
			args = append(args, "permissions")
		} else {
			args = append(args, pkg)
		}
	}
	return c.run(ctx, args...)
}

// Open membuka URL / deep link di device.
func (c *binaryClient) Open(ctx context.Context, serial, url string) (string, error) {
	return c.Shell(ctx, serial, "am start -a android.intent.action.VIEW -d "+url)
}

func (c *binaryClient) Close() error { return nil }

// binaryStream adalah stream untuk mode binary.
type binaryStream struct {
	cmd    *exec.Cmd
	reader *io.PipeReader
}

func (s *binaryStream) Read(p []byte) (int, error) { return s.reader.Read(p) }

func (s *binaryStream) Close() error {
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	return s.reader.Close()
}

// sortAppInfos mengurutkan AppInfo berdasarkan nama package.
func sortAppInfos(apps []AppInfo) {
	for i := 0; i < len(apps); i++ {
		for j := i + 1; j < len(apps); j++ {
			if apps[j].Package < apps[i].Package {
				apps[i], apps[j] = apps[j], apps[i]
			}
		}
	}
}

// parsePIDs mengurai daftar PID dari output `pidof`.
func parsePIDs(out string) []int {
	var pids []int
	for _, f := range strings.Fields(out) {
		if n, err := strconv.Atoi(f); err == nil && n > 0 {
			pids = append(pids, n)
		}
	}
	return pids
}

// parsePS mengurai PID dari output `ps -A -o PID,NAME` yang cocok dengan package.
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
