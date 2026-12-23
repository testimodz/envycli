// Package device memilih target device dan mendeteksi metadata perangkat.
package device

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/testimodz/envycli/internal/adb"
)

// ErrNoDevices dikembalikan jika tidak ada device online yang cocok.
var ErrNoDevices = errors.New("tidak ada device online")

// Filter memilih device dari daftar: serial eksplisit, atau semua yang online.
type Filter struct {
	Serials []string
	All     bool
}

// Resolve memilih device dari hasil `adb devices`.
// Jika Serials diisi, hanya serial itu yang dipakai (harus online).
// Jika kosong, semua device berstatus "device" dipakai.
func Resolve(devs []adb.Device, f Filter) ([]adb.Device, error) {
	if len(f.Serials) > 0 {
		var out []adb.Device
		bySerial := map[string]adb.Device{}
		for _, d := range devs {
			bySerial[d.Serial] = d
		}
		for _, s := range f.Serials {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			d, ok := bySerial[s]
			if !ok {
				return nil, fmt.Errorf("device %q tidak ditemukan", s)
			}
			if !d.Online() {
				return nil, fmt.Errorf("device %q berstatus %s (tidak online)", s, d.State)
			}
			out = append(out, d)
		}
		if len(out) == 0 {
			return nil, ErrNoDevices
		}
		return out, nil
	}
	var out []adb.Device
	for _, d := range devs {
		if d.Online() {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, ErrNoDevices
	}
	return out, nil
}

// Info adalah metadata lengkap satu device dari getprop.
type Info struct {
	Serial         string `json:"serial"`
	Model          string `json:"model"`
	Product        string `json:"product"`
	Device         string `json:"device"`
	AndroidVersion string `json:"android_version"`
	SDK            string `json:"sdk"`
	Connection     string `json:"connection"`
	State          string `json:"state"`
	Online         bool   `json:"online"`
}

// Describe melengkapi Device dengan getprop (model, versi Android, SDK).
func Describe(ctx context.Context, c *adb.Client, d adb.Device) Info {
	info := Info{
		Serial:     d.Serial,
		Model:      d.Model,
		Product:    d.Product,
		Device:     d.Device,
		Connection: d.Connection(),
		State:      d.State,
		Online:     d.Online(),
	}
	if !d.Online() {
		return info
	}
	if v, err := c.GetProp(ctx, d.Serial, "ro.product.model"); err == nil && v != "" {
		info.Model = v
	}
	if v, err := c.GetProp(ctx, d.Serial, "ro.product.name"); err == nil && v != "" {
		info.Product = v
	}
	if v, err := c.GetProp(ctx, d.Serial, "ro.product.device"); err == nil && v != "" {
		info.Device = v
	}
	if v, err := c.GetProp(ctx, d.Serial, "ro.build.version.release"); err == nil {
		info.AndroidVersion = v
	}
	if v, err := c.GetProp(ctx, d.Serial, "ro.build.version.sdk"); err == nil {
		info.SDK = v
	}
	return info
}
