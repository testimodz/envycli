package adb

import "testing"

func TestParseDevices(t *testing.T) {
	out := `List of devices attached
R58M123ABC             device usb:1-1 product:beyond1q model:SM_G973F device:beyond1q transport_id:1
192.168.1.20:5555      device product:redmi model:Redmi_Note_8 device:lavender transport_id:2
emulator-5554          offline transport_id:3
FA99XXXX               unauthorized usb:1-2 transport_id:4
`
	devs := ParseDevices(out)
	if len(devs) != 4 {
		t.Fatalf("expected 4 devices, got %d: %+v", len(devs), devs)
	}
	if devs[0].Serial != "R58M123ABC" || devs[0].Model != "SM_G973F" || devs[0].Connection() != "usb" || !devs[0].Online() {
		t.Errorf("unexpected device[0]: %+v", devs[0])
	}
	if devs[1].Connection() != "tcp" || !devs[1].Online() {
		t.Errorf("expected tcp online device, got %+v", devs[1])
	}
	if devs[2].Online() || devs[2].State != "offline" {
		t.Errorf("expected offline device, got %+v", devs[2])
	}
	if devs[3].Online() || devs[3].State != "unauthorized" {
		t.Errorf("expected unauthorized device, got %+v", devs[3])
	}
}

func TestParsePIDsAndPS(t *testing.T) {
	if pids := parsePIDs("1234 5678\n"); len(pids) != 2 || pids[0] != 1234 || pids[1] != 5678 {
		t.Fatalf("parsePIDs got %v", pids)
	}
	ps := `  PID NAME
 1234 com.example.app
 1300 com.example.app:remote
 1400 com.example.app2
`
	pids := parsePS(ps, "com.example.app")
	if len(pids) != 2 || pids[0] != 1234 || pids[1] != 1300 {
		t.Fatalf("parsePS got %v", pids)
	}
}
