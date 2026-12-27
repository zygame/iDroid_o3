// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/blacktop/go-plist"
)

func TestCameraDuoFrontBases(t *testing.T) {
	dir := t.TempDir()
	const high = "AVCaptureSessionPresetHigh"
	const hd = "AVCaptureSessionPreset1920x1080"
	const photo = "AVCaptureSessionPresetPhoto"
	preset := map[string]any{high: hd, hd: map[string]any{}, photo: map[string]any{}, "Common": map[string]any{"CameraSpecial": true}}
	base := map[string]any{
		"mediaType": "vide", "hasFlash": true, "SensorOutputLargerThanImageCircle": true,
		"MultiStream": map[string]any{"AVCaptureSessionPresets": preset,
			"AVCaptureDeviceFormats":  map[string]any{"preset": map[string]any{}},
			"FigCaptureStreamFormats": map[string]any{"Photo": map[string]any{"SensorWidth": 4896, "SensorHeight": 4896}},
			"DepthDataFormats":        map[string]any{"unused": true}},
	}
	refs := []any{map[string]any{"uniqueName": "Back Camera", "MultiStream": map[string]any{"AVCaptureSessionPresets": preset}}}
	for _, candidate := range duoFrontBases {
		if err := writePlist(filepath.Join(dir, candidate.file), base); err != nil {
			t.Fatal(err)
		}
		refs = append(refs, map[string]any{"uniqueName": candidate.name, "deviceInfoBase": candidate.file})
	}
	meta := map[string]any{"uniqueName": "Front Ultra Wide Metadata Camera", "deviceInfoBase": "BostonFrontMetadataCamera-DeviceInfoBase.plist"}
	refs = append(refs, meta, refs[1])
	if err := writePlist(filepath.Join(dir, "BostonFrontMetadataCamera-DeviceInfoBase.plist"), base); err != nil {
		t.Fatal(err)
	}
	makeProfile := func(devs []any, root string, wantFront bool, host bool) {
		t.Helper()
		source, err := plist.Marshal(map[string]any{"AVCaptureDevices": devs}, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		inventory := map[string]cameraLens{"Back Camera": {Width: 4096, Height: 3072}}
		if host {
			inventory["Front Camera"] = cameraLens{Width: 2304, Height: 1728, MaxFrameRate: 60}
		}
		out, err := configureCameraProfileAt(source, inventory, false, root, "lhasa")
		if err != nil {
			t.Fatal(err)
		}
		var loaded struct{ AVCaptureDevices []map[string]any }
		if _, err = plist.Unmarshal(out, &loaded); err != nil {
			t.Fatal(err)
		}
		want := 1
		if wantFront {
			want = 2
		}
		if len(loaded.AVCaptureDevices) != want || loaded.AVCaptureDevices[0]["uniqueName"] != "Back Camera" {
			t.Fatalf("expected back and front=%v, got %d devices", wantFront, len(loaded.AVCaptureDevices))
		}
		if !wantFront {
			return
		}
		d := loaded.AVCaptureDevices[1]
		mode, _ := plistInt(d["iDroidStream"])
		if mode != 7 || d["iDroidPortType"] != "PortTypeFront" || d["uniqueName"] != "Front Camera" || d["mediaType"] != "vide" {
			t.Fatal("front identity")
		}
		if d["hasFlash"] != false || d["deviceInfoBase"] != nil || d["SensorOutputLargerThanImageCircle"] != nil {
			t.Fatal("leaked unbridged hardware settings")
		}
		multi := d["MultiStream"].(map[string]any)
		fig := multi["FigCaptureStreamFormats"].(map[string]any)
		f := fig["1920x1440"].(map[string]any)
		max, _ := plistInt(f["MaxFrameRate"])
		v := multi["AVCaptureSessionPresets"].(map[string]any)
		if len(fig) != 1 || max != 60 || multi["DepthDataFormats"] != nil || v[high] == nil || len(v["Common"].(map[string]any)) != 0 {
			t.Fatal("invalid generated formats")
		}
	}
	makeProfile(refs, dir, true, true)
	makeProfile(refs, "", false, true)
	makeProfile(refs, dir, false, false)
	makeProfile([]any{refs[0], meta}, dir, false, true)
	fake := map[string]any{"uniqueName": "Outer Wide Camera", "deviceInfoBase": "../" + duoFrontBases[0].file}
	makeProfile([]any{refs[0], fake}, dir, false, true)
	for i, candidate := range duoFrontBases {
		makeProfile([]any{refs[0], refs[i+1]}, dir, true, true)
		if err := os.WriteFile(filepath.Join(dir, candidate.file), []byte("corrupt"), 0644); err != nil {
			t.Fatal(err)
		}
		makeProfile(refs, dir, i+1 < len(duoFrontBases), true)
	}
	for _, invalid := range []any{"missing", high, nil, 1} {
		preset[high] = invalid
		if invalid == nil {
			delete(preset, high)
		}
		if err := writePlist(filepath.Join(dir, duoFrontBases[0].file), base); err != nil {
			t.Fatal(err)
		}
		makeProfile(refs, dir, false, true)
	}
}
