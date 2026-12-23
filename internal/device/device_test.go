package device

import (
	"testing"

	"github.com/testimodz/envycli/internal/adb"
)

func TestResolve(t *testing.T) {
	devs := []adb.Device{
		{Serial: "A", State: "device"},
		{Serial: "B", State: "offline"},
		{Serial: "C", State: "device"},
	}
	got, err := Resolve(devs, Filter{})
	if err != nil || len(got) != 2 || got[0].Serial != "A" || got[1].Serial != "C" {
		t.Fatalf("Resolve all got %+v err %v", got, err)
	}
	got, err = Resolve(devs, Filter{Serials: []string{"C"}})
	if err != nil || len(got) != 1 || got[0].Serial != "C" {
		t.Fatalf("Resolve serial got %+v err %v", got, err)
	}
	if _, err := Resolve(devs, Filter{Serials: []string{"B"}}); err == nil {
		t.Fatal("expected error for offline device")
	}
	if _, err := Resolve(devs, Filter{Serials: []string{"Z"}}); err == nil {
		t.Fatal("expected error for unknown device")
	}
	if _, err := Resolve([]adb.Device{{Serial: "B", State: "offline"}}, Filter{}); err != ErrNoDevices {
		t.Fatalf("expected ErrNoDevices, got %v", err)
	}
}
