// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/blacktop/go-plist"
)

func TestCameraDuoLhasa(t *testing.T) {
	dir := t.TempDir()
	const photo = "AVCaptureSessionPresetPhoto"
	preset := map[string]any{"Common": map[string]any{}, photo: map[string]any{}, "AVCaptureSessionPresetHigh": map[string]any{}, "AVCaptureSessionPreset3840x2160": map[string]any{}}
	multi := map[string]any{"AVCaptureSessionPresets": preset, "AVCaptureDeviceFormats": map[string]any{"some": map[string]any{}},
		"FigCaptureStreamFormats": map[string]any{"some": map[string]any{"SensorWidth": 4096, "SensorHeight": 3072}}}
	ref := duoFrontBases[0]
	if err := writePlist(filepath.Join(dir, ref.file), map[string]any{"mediaType": "vide", "MultiStream": multi}); err != nil {
		t.Fatal(err)
	}
	devs := []any{map[string]any{"uniqueName": "Back Camera", "MultiStream": multi, "hasFlash": true, "unbridged": true},
		map[string]any{"uniqueName": ultraWideCamera, "MultiStream": multi}, map[string]any{"uniqueName": ref.name, "deviceInfoBase": ref.file}, map[string]any{"uniqueName": "Microphone"}}
	source, err := plist.Marshal(map[string]any{"AVCaptureDevices": devs, "AVCaptureDeviceCommonSettings": map[string]any{"DepthDataDeliveryConfigurations": "unused", "HEVCPreferred": true}}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, host, root string
		front            int
		mic, basic       bool
	}{
		{"lhasa", "lhasa", dir, 2304, false, true}, {"with-microphone", "lhasa", dir, 2304, true, true},
		{"different-model", "other", dir, 2304, false, false}, {"unrecognized-front", "lhasa", dir, 2048, false, false},
		{"no-duo", "lhasa", "", 2304, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lenses := map[string]cameraLens{"Back Camera": {Width: 4096, Height: 3072}, ultraWideCamera: {Width: 4096, Height: 3072}, "Front Camera": {Width: tc.front, Height: tc.front * 3 / 4}}
			out, err := configureCameraProfileAt(source, lenses, tc.mic, tc.root, tc.host)
			if err != nil {
				t.Fatal(err)
			}
			var cfg struct {
				AVCaptureDevices              []map[string]any
				AVCaptureDeviceCommonSettings map[string]any
			}
			if _, err = plist.Unmarshal(out, &cfg); err != nil {
				t.Fatal(err)
			}
			want := 2
			if tc.mic {
				want++
			}
			if len(cfg.AVCaptureDevices) != want || lenses["Back Camera"].Width != 4096 {
				t.Fatalf("devices: %d, want %d, mutated inventory: %v", len(cfg.AVCaptureDevices), want, lenses)
			}
			if !tc.basic {
				if cfg.AVCaptureDevices[0]["unbridged"] != true || cfg.AVCaptureDevices[1]["uniqueName"] != ultraWideCamera || cfg.AVCaptureDeviceCommonSettings["HEVCPreferred"] != true {
					t.Fatal("unrelated device modified")
				}
				return
			}
			if tc.mic && cfg.AVCaptureDevices[2]["uniqueName"] != "Microphone" {
				t.Fatal("lost microphone")
			}
			if cfg.AVCaptureDeviceCommonSettings["DepthDataDeliveryConfigurations"] != nil || cfg.AVCaptureDeviceCommonSettings["HEVCPreferred"] != false {
				t.Fatal("unbridged effects advertised")
			}
			for i, wantStream := range []int{5, 7} {
				d := cfg.AVCaptureDevices[i]
				stream, _ := plistInt(d["iDroidStream"])
				if stream != wantStream || d["unbridged"] != nil || d["hasFlash"] != false {
					t.Fatal("bad device")
				}
				if d["uniqueName"] != []string{"Back Camera", "Front Camera"}[i] ||
					d["iDroidPortType"] != []string{"PortTypeBack", "PortTypeFront"}[i] {
					t.Fatal("preview cannot identify the physical stream by port")
				}
				m := d["MultiStream"].(map[string]any)
				f := m["AVCaptureDeviceFormats"].(map[string]any)
				p := m["AVCaptureSessionPresets"].(map[string]any)
				size := fmt.Sprintf("%dx%d", duoSensorWidth, duoSensorHeight)
				fig := m["FigCaptureStreamFormats"].(map[string]any)
				sensor, _ := fig[size].(map[string]any)
				w, _ := plistInt(sensor["SensorWidth"])
				h, _ := plistInt(sensor["SensorHeight"])
				if len(fig) != 1 || w != 1920 || h != 1440 {
					t.Fatalf("unexpected Duo preview sensor sizes: %v", fig)
				}
				if f[size] == nil || p[photo].(map[string]any)["DeviceFormat"] != size || p["AVCaptureSessionPreset3840x2160"] != nil {
					t.Fatal("invalid photo or video preset")
				}
				for _, v := range f {
					if v.(map[string]any)["MultiCamSupported"] != nil {
						t.Fatal("unexpected multi-camera support")
					}
				}
			}
		})
	}
}
