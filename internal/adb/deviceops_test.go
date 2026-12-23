package adb

import "testing"

func TestParsePackageList(t *testing.T) {
	out := `package:com.example.app versionCode:12
package:com.whatsapp
package:com.example.app versionCode:12
`
	apps := ParsePackageList(out)
	if len(apps) != 2 {
		t.Fatalf("got %d apps: %+v", len(apps), apps)
	}
	if apps[0].Package != "com.example.app" || apps[0].Version != "12" {
		t.Errorf("unexpected app[0]: %+v", apps[0])
	}
}

func TestParseDumpsysVersions(t *testing.T) {
	out := `Packages:
  Package [com.example.app] (abc):
    versionCode=12 minSdk=24 targetSdk=33
    versionName=1.2.3
  Package [com.other] (def):
    versionCode=1
    versionName=0.1
`
	m := ParseDumpsysVersions(out)
	if m["com.example.app"] != "1.2.3" || m["com.other"] != "0.1" {
		t.Fatalf("unexpected versions: %+v", m)
	}
}

func TestParseIPAndSizeAndBatteryAndDF(t *testing.T) {
	if ip := ParseIPRoute("default via 192.168.1.1 dev wlan0 src 192.168.1.50 metric 600"); ip != "192.168.1.50" {
		t.Errorf("ParseIPRoute got %q", ip)
	}
	if ip := ParseIPRoute("local 127.0.0.1 dev lo src 127.0.0.1"); ip != "" {
		t.Errorf("ParseIPRoute loopback should be ignored, got %q", ip)
	}
	if ip := ParseIPAddr("    inet 10.0.0.7/24 brd 10.0.0.255 scope global wlan0"); ip != "10.0.0.7" {
		t.Errorf("ParseIPAddr got %q", ip)
	}
	if sz := ParseWmSize("Physical size: 1080x2400\nOverride size: 720x1600\n"); sz != "720x1600" {
		t.Errorf("ParseWmSize got %q", sz)
	}
	b := ParseBattery("  level: 85\n  status: 3\n  temperature: 315\n")
	if b.Level != 85 || b.Status != "discharging" || b.Temperature != 31.5 {
		t.Errorf("ParseBattery got %+v", b)
	}
	st := ParseDF("Filesystem     1K-blocks     Used Available Use% Mounted on\n/dev/block/dm-5 115343360 50000000  65343360  44% /data\n")
	if st.Total != 115343360*1024 || st.Avail != 65343360*1024 {
		t.Errorf("ParseDF got %+v", st)
	}
}
