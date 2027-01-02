// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/blacktop/go-plist"
)

func TestCameraInstallAndUpgrade(t *testing.T) {
	root := t.TempDir()
	profilePath := filepath.Join(root, cameraProfile)
	if err := os.MkdirAll(filepath.Dir(profilePath), 0755); err != nil {
		t.Fatal(err)
	}
	var devices []any
	for _, name := range []string{"Back Camera", "Front Camera"} {
		devices = append(devices, map[string]any{"uniqueName": name, "MultiStream": map[string]any{"AVCaptureSessionPresets": map[string]any{"Common": map[string]any{}, "Photo": map[string]any{}, "Video": map[string]any{}}}})
	}
	devices = append(devices, map[string]any{"uniqueName": "Microphone"})
	if err := writePlist(profilePath, map[string]any{
		"AVCaptureDevices": devices,
		"AVCaptureDeviceCommonSettings": map[string]any{
			"initialMemoryPoolSizeDistributionsMB": map[string]any{"Default": 100, "RealTime": 200, "WriteCombine": 50},
			"BackgroundBlurSupported":              true,
			"SemanticRenderingVersion":             3,
			"SWFRVersion":                          2,
			"DCProcessorVersion":                   1,
			"softISPSupported":                     true,
		},
	}); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "DeviceTree")
	if err := os.WriteFile(tree, tinyTree(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := installRegistry(root, tree); err != nil {
		t.Fatal(err)
	}
	// Older local IPSW installs retain only the generated registry.
	if err := os.Remove(filepath.Join(root, registryDir, registryTree)); err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "provider")
	caps := filepath.Join(t.TempDir(), "caps.json")
	run := func(payload, inventory string) {
		t.Helper()
		if err := os.WriteFile(module, []byte(payload), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(caps, []byte(inventory), 0644); err != nil {
			t.Fatal(err)
		}
		if err := cameraCmd([]string{root, module, caps}); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	original := read(profilePath)
	rear := `{"Back Camera":{"width":4096,"height":3072}}`
	both := `{"Back Camera":{"width":4096,"height":3072},"Front Camera":{"width":3264,"height":2448}}`
	run("first", rear)
	registry := filepath.Join(root, registryDir, registryFile)
	first := read(registry)
	run("first", rear)
	if !bytes.Equal(first, read(registry)) {
		t.Fatal("second boot changed service IDs or duplicated services")
	}
	pref := filepath.Join(root, "private/var/mobile/Library/Preferences/com.apple.camera.plist")
	var defaults struct {
		CAMUserPreferenceCaptureEncodingBehavior                           int
		CAMUserPreferenceDidPerformSpatialOverCaptureHighEfficiencyUpgrade bool
	}
	if _, err := plist.Unmarshal(read(pref), &defaults); err != nil || defaults.CAMUserPreferenceCaptureEncodingBehavior != 1 || !defaults.CAMUserPreferenceDidPerformSpatialOverCaptureHighEfficiencyUpgrade {
		t.Fatalf("first-launch encoding preferences = %+v, error %v", defaults, err)
	}
	if err := writePlist(pref, map[string]any{"CAMUserPreferenceCaptureEncodingBehavior": 2, "other": true}); err != nil {
		t.Fatal(err)
	}
	chosen := read(pref)
	act := filepath.Join(filepath.Dir(pref), "com.apple.act.plist")
	var panorama map[string]any
	if _, err := plist.Unmarshal(read(act), &panorama); err != nil || panorama["robustPano.enable"] != false {
		t.Fatalf("panorama preferences = %v, error %v", panorama, err)
	}
	if err := writePlist(act, map[string]any{"robustPano.enable": true, "other": true}); err != nil {
		t.Fatal(err)
	}
	explicit := read(act)
	run("updated", both)
	if !bytes.Equal(explicit, read(act)) {
		t.Fatal("upgrade replaced panorama preferences")
	}
	if !bytes.Equal(chosen, read(pref)) {
		t.Fatal("upgrade replaced user preferences")
	}
	if !bytes.Equal(original, read(profilePath+".idroid-original")) {
		t.Fatal("upgrade replaced source profile")
	}
	if string(read(filepath.Join(root, "System/Library/MediaCapture/ISP.mediacapture"))) != "updated" {
		t.Fatal("provider was not upgraded")
	}
	if _, err := os.Stat(filepath.Join(root, duoCameraProvider)); !os.IsNotExist(err) {
		t.Fatal("a D27 root must not get the Duo-only provider")
	}
	var got map[string]any
	if _, err := plist.Unmarshal(read(profilePath), &got); err != nil {
		t.Fatal(err)
	}
	if len(got["AVCaptureDevices"].([]any)) != 2 {
		t.Fatal("upgrade lost the front camera")
	}
	withoutMic := read(profilePath)
	if err := cameraCmd([]string{root, module, caps, "-microphone"}); err != nil {
		t.Fatal(err)
	}
	var enabled struct{ AVCaptureDevices []map[string]any }
	if _, err := plist.Unmarshal(read(profilePath), &enabled); err != nil {
		t.Fatal(err)
	}
	if len(enabled.AVCaptureDevices) != 3 || enabled.AVCaptureDevices[2]["uniqueName"] != "Microphone" {
		t.Fatalf("missing microphone on upgrade: %v", enabled.AVCaptureDevices)
	}
	run("updated", both)
	if !bytes.Equal(withoutMic, read(profilePath)) {
		t.Fatal("disabling microphone did not restore the camera-only profile")
	}
	common := got["AVCaptureDeviceCommonSettings"].(map[string]any)
	pools := common["initialMemoryPoolSizeDistributionsMB"].(map[string]any)
	if pools["RealTime"] != uint64(24) || common["BackgroundBlurSupported"] != false ||
		common["SemanticRenderingVersion"] != uint64(0) || common["SWFRVersion"] != uint64(0) ||
		common["DCProcessorVersion"] != uint64(0) {
		t.Fatalf("common camera settings not trimmed: %#v", common)
	}
	for _, class := range []string{"AppleCamera", "AppleM2ScalerCSCDriver"} {
		if !bytes.Contains(first, []byte(class)) {
			t.Fatalf("missing registry class %s", class)
		}
	}
}

func TestCameraUltraWide(t *testing.T) {
	presets := func() map[string]any {
		return map[string]any{"AVCaptureSessionPresets": map[string]any{"Common": map[string]any{}, "Photo": map[string]any{}}}
	}
	profile := func(names ...string) []byte {
		var devices []any
		for _, name := range names {
			devices = append(devices, map[string]any{"uniqueName": name, "MultiStream": presets()})
		}
		b, err := plist.Marshal(map[string]any{"AVCaptureDevices": devices}, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	lens := cameraLens{Width: 4080, Height: 3060, OpticalZoomMax: 3.2}
	ultra := lens
	ultra.OpticalZoomMax = 4.8
	three := map[string]cameraLens{"Back Camera": lens, "Front Camera": lens, ultraWideCamera: ultra}
	out, err := configureCameraProfile(profile("Back Camera", "Back Dual Wide Camera", "Back Ultra Wide Camera", "Front Camera"), three, false)
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ AVCaptureDevices []map[string]any }
	if _, err := plist.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	streams := map[string]uint64{}
	for _, d := range got.AVCaptureDevices {
		name := d["uniqueName"].(string)
		streams[name] = d["iDroidStream"].(uint64)
		expected := map[string]any{"Back Camera": 3.2, ultraWideCamera: 4.8}
		if got := d["iDroidOpticalZoomMax"]; got != expected[name] {
			t.Errorf("%s optical limit = %v, want %v", name, got, expected[name])
		}
	}
	if len(streams) != 3 || streams["Back Camera"] != 5 || streams["Back Ultra Wide Camera"] != 6 || streams["Front Camera"] != 7 {
		t.Fatalf("streams = %v", streams)
	}
	legacy, err := configureCameraProfile(out, map[string]cameraLens{
		"Back Camera": {Width: 4080, Height: 3060},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	var old struct{ AVCaptureDevices []map[string]any }
	if _, err := plist.Unmarshal(legacy, &old); err != nil || len(old.AVCaptureDevices) != 1 ||
		old.AVCaptureDevices[0]["iDroidOpticalZoomMax"] != nil {
		t.Fatalf("legacy inventory left optical control enabled: %v", err)
	}
	// A profile without an ultra wide device keeps the other two.
	if out, err = configureCameraProfile(profile("Back Camera", "Front Camera"), three, false); err != nil {
		t.Fatal(err)
	}
	var two struct{ AVCaptureDevices []map[string]any }
	if _, err := plist.Unmarshal(out, &two); err != nil || len(two.AVCaptureDevices) != 2 {
		t.Fatalf("without the device: %d devices, error %v", len(two.AVCaptureDevices), err)
	}
	for name, want := range map[string]string{"Back SuperWide Camera": ultraWideCamera, "Back Dual Wide Camera": "", "Back Triple Camera": "", "Front Camera": "Front Camera"} {
		if got := profileLensName(name); got != want {
			t.Errorf("profileLensName(%q) = %q, want %q", name, got, want)
		}
	}
}

// D27 on an S24 Ultra: the ultra wide device has no session presets of its own. It takes the
// back camera's names.
func TestCameraUltraWideWithoutPresets(t *testing.T) {
	device := func(name string, presets bool) map[string]any {
		multi := map[string]any{}
		if presets {
			multi["AVCaptureSessionPresets"] = map[string]any{"Common": map[string]any{}, "Photo": map[string]any{}, "High": map[string]any{}}
		}
		return map[string]any{"uniqueName": name, "MultiStream": multi}
	}
	lens := cameraLens{Width: 4080, Height: 3060}
	three := map[string]cameraLens{"Back Camera": lens, "Front Camera": lens, ultraWideCamera: lens}
	build := func(devices ...any) []map[string]any {
		b, err := plist.Marshal(map[string]any{"AVCaptureDevices": devices}, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		out, err := configureCameraProfile(b, three, false)
		if err != nil {
			t.Fatal(err)
		}
		var got struct{ AVCaptureDevices []map[string]any }
		if _, err := plist.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		return got.AVCaptureDevices
	}
	ultra := device(ultraWideCamera, false)
	ultra["geometricDistortionCorrection"] = true
	ultra["GeometricDistortionCorrectionExpandsImageDimensions"] = true
	got := build(device("Back Camera", true), ultra, device("Front Camera", true))
	if len(got) != 3 {
		t.Fatalf("%d devices, want 3", len(got))
	}
	for _, d := range got {
		if d["uniqueName"] != ultraWideCamera {
			continue
		}
		for _, key := range []string{"geometricDistortionCorrection", "GeometricDistortionCorrectionExpandsImageDimensions"} {
			if _, ok := d[key]; ok {
				t.Errorf("Camera2 ultra wide still advertises %s", key)
			}
		}
		presets := d["MultiStream"].(map[string]any)["AVCaptureSessionPresets"].(map[string]any)
		if _, ok := presets["Photo"]; !ok || len(presets) != 3 {
			t.Fatalf("ultra wide presets = %v", presets)
		}
	}
}

// An iPad's firmware: its profile is J310's, its front camera the ultra wide one, and the
// provider still reads the D27 path.
func TestCameraPadProfile(t *testing.T) {
	root := t.TempDir()
	pad := filepath.Join(root, padCameraProfile)
	if err := os.MkdirAll(filepath.Dir(pad), 0755); err != nil {
		t.Fatal(err)
	}
	var devices []any
	for _, name := range []string{"Back Camera", "Front Ultra Wide Camera", "Front Virtual Camera"} {
		devices = append(devices, map[string]any{"uniqueName": name, "MultiStream": map[string]any{"AVCaptureSessionPresets": map[string]any{"Common": map[string]any{}, "Photo": map[string]any{}}}})
	}
	if err := writePlist(pad, map[string]any{"AVCaptureDevices": devices}); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "DeviceTree")
	if err := os.WriteFile(tree, tinyTree(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := installRegistry(root, tree); err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "provider")
	caps := filepath.Join(t.TempDir(), "caps.json")
	if err := os.WriteFile(module, []byte("provider"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(caps, []byte(`{"Back Camera":{"width":4096,"height":3072},"Front Camera":{"width":3840,"height":2160}}`), 0644); err != nil {
		t.Fatal(err)
	}
	for boot := 0; boot < 2; boot++ {
		if err := cameraCmd([]string{root, module, caps}); err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(pad)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, "private/var/mobile/Library/Preferences/com.apple.act.plist")); !os.IsNotExist(err) {
			t.Fatal("phone panorama default applied to iPad")
		}
		got, err := os.ReadFile(filepath.Join(root, cameraProfile))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("boot %d: the provider's copy differs from the iPad's profile (%v)", boot, err)
		}
		var profile map[string]any
		if _, err := plist.Unmarshal(got, &profile); err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, entry := range profile["AVCaptureDevices"].([]any) {
			d := entry.(map[string]any)
			found = append(found, fmt.Sprint(d["uniqueName"], "=", d["iDroidStream"]))
		}
		if got := strings.Join(found, ","); got != "Back Camera=5,Front Camera=7" {
			t.Fatalf("boot %d: devices %s", boot, got)
		}
	}
}

func TestCameraResolutionPresets(t *testing.T) {
	for _, lens := range []cameraLens{{Width: 4096, Height: 3072}, {Width: 2304, Height: 1728}, {Width: 640, Height: 480}, {Width: 320, Height: 240}} {
		presets := map[string]any{"AVCaptureSessionPreset640x480": map[string]any{}, "High": map[string]any{}, "Photo": map[string]any{}}
		for _, size := range []string{"1280x720", "1920x1080", "3840x2160"} {
			presets["AVCaptureSessionPreset"+size] = map[string]any{}
		}
		source, err := plist.Marshal(map[string]any{"AVCaptureDevices": []any{map[string]any{
			"uniqueName": "Front Camera", "MultiStream": map[string]any{"AVCaptureSessionPresets": presets},
		}}}, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		out, err := configureCameraProfile(source, map[string]cameraLens{"Front Camera": lens}, false)
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			AVCaptureDevices []struct {
				MultiStream struct {
					AVCaptureSessionPresets map[string]struct{ DeviceFormat string }
					AVCaptureDeviceFormats  map[string]struct {
						Width, Height       int
						CaptureStreamFormat string
					}
				}
			}
		}
		if _, err := plist.Unmarshal(out, &result); err != nil {
			t.Fatal(err)
		}
		m := result.AVCaptureDevices[0].MultiStream
		sensor := fmt.Sprintf("%dx%d", lens.Width, lens.Height)
		for _, width := range []int{1280, 1920, 3840} {
			key := fmt.Sprintf("AVCaptureSessionPreset%dx%d", width, width*9/16)
			got := m.AVCaptureDeviceFormats[m.AVCaptureSessionPresets[key].DeviceFormat]
			want := m.AVCaptureDeviceFormats[m.AVCaptureSessionPresets["High"].DeviceFormat]
			if lens.Width >= width && lens.Height >= width*9/16 {
				want.Width, want.Height = width, width*9/16
			}
			if got != want || got.CaptureStreamFormat != sensor {
				t.Fatalf("%s %s = %+v, want %+v", sensor, key, got, want)
			}
		}
		vga := m.AVCaptureDeviceFormats[m.AVCaptureSessionPresets["AVCaptureSessionPreset640x480"].DeviceFormat]
		if vga.Width != min(lens.Width, 640) || vga.Height != min(lens.Height, 480) || vga.CaptureStreamFormat != sensor {
			t.Fatalf("%s VGA format = %+v", sensor, vga)
		}
		if m.AVCaptureSessionPresets["Photo"].DeviceFormat != sensor || (lens.Width >= 1280 && m.AVCaptureSessionPresets["High"].DeviceFormat != "720p30") {
			t.Fatalf("other presets changed: %+v", m.AVCaptureSessionPresets)
		}
	}
}

func TestCameraKeepsMicrophonePresets(t *testing.T) {
	mic := map[string]any{
		"uniqueName":                 "Microphone",
		"AVCaptureSessionPresetHigh": map[string]any{"TestAudioSetting": true},
	}
	source, err := plist.Marshal(map[string]any{"AVCaptureDevices": []any{
		mic,
		map[string]any{"uniqueName": "Back Dual Wide Camera"},
		map[string]any{"uniqueName": "Back Camera", "MultiStream": map[string]any{
			"AVCaptureSessionPresets": map[string]any{"Video": map[string]any{}},
		}},
	}}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	lenses := map[string]cameraLens{"Front Camera": {Width: 1280, Height: 720}}
	if _, err := configureCameraProfile(source, lenses, true); err == nil {
		t.Fatal("microphone satisfied a missing lens")
	}
	lenses = map[string]cameraLens{"Back Camera": {Width: 1280, Height: 720}}
	for _, withMic := range []bool{false, true} {
		out, err := configureCameraProfile(source, lenses, withMic)
		if err != nil {
			t.Fatal(err)
		}
		var got struct{ AVCaptureDevices []map[string]any }
		if _, err := plist.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		devices := got.AVCaptureDevices
		if len(devices) == 0 || devices[0]["uniqueName"] != "Back Camera" {
			t.Fatalf("missing back camera: %v", devices)
		}
		if withMic {
			if len(devices) != 2 || !reflect.DeepEqual(devices[1], mic) {
				t.Fatalf("expected the original microphone, got %v", devices)
			}
		} else if len(devices) != 1 {
			t.Fatalf("unexpected devices without input: %v", devices)
		}
	}
}

func TestCameraBackARKitFormats(t *testing.T) {
	makeProfile := func(backExtra map[string]any, common map[string]any) []byte {
		back := map[string]any{
			"uniqueName": "Back Camera",
			"MultiStream": map[string]any{
				"AVCaptureSessionPresets": map[string]any{
					"Common": map[string]any{},
					"Photo":  map[string]any{},
					"High":   map[string]any{},
				},
			},
		}
		for k, v := range backExtra {
			back[k] = v
		}
		front := map[string]any{
			"uniqueName": "Front Camera",
			"MultiStream": map[string]any{
				"AVCaptureSessionPresets": map[string]any{
					"Common": map[string]any{},
					"Photo":  map[string]any{},
					"High":   map[string]any{},
				},
			},
		}
		doc := map[string]any{"AVCaptureDevices": []any{back, front}}
		if common != nil {
			doc["AVCaptureDeviceCommonSettings"] = common
		}
		b, err := plist.Marshal(doc, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	decode := func(b []byte) (map[string]map[string]any, map[string]any) {
		var got map[string]any
		if _, err := plist.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		byName := map[string]map[string]any{}
		for _, entry := range got["AVCaptureDevices"].([]any) {
			d := entry.(map[string]any)
			byName[d["uniqueName"].(string)] = d
		}
		common, _ := got["AVCaptureDeviceCommonSettings"].(map[string]any)
		return byName, common
	}
	checkARKitFmt := func(t *testing.T, formats map[string]any, key string, wantW, wantH uint64, wantStream string) {
		t.Helper()
		f, ok := formats[key].(map[string]any)
		if !ok {
			t.Fatalf("missing format %s in %v", key, formats)
		}
		if f["Width"] != wantW || f["Height"] != wantH || f["CaptureStreamFormat"] != wantStream ||
			f["MaxFrameRateOverride"] != uint64(30) || f["MultiCamSupported"] != true {
			t.Fatalf("format %s = %#v, want %dx%d@30 stream=%s MultiCamSupported=true", key, f, wantW, wantH, wantStream)
		}
	}

	// Case 1: Back 4096x3072 with visionDataDeliverySupported=true, Front 3264x2448, common visionDataDeliverySupported=true.
	out, err := configureCameraProfile(
		makeProfile(map[string]any{"visionDataDeliverySupported": true}, map[string]any{"visionDataDeliverySupported": true}),
		map[string]cameraLens{"Back Camera": {Width: 4096, Height: 3072}, "Front Camera": {Width: 3264, Height: 2448}},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	devs, common := decode(out)
	if devs["Back Camera"]["visionDataDeliverySupported"] != false {
		t.Fatalf("Back visionDataDeliverySupported = %#v, want false", devs["Back Camera"]["visionDataDeliverySupported"])
	}
	if common["visionDataDeliverySupported"] != false {
		t.Fatalf("common visionDataDeliverySupported = %#v, want false", common["visionDataDeliverySupported"])
	}
	backFmts := devs["Back Camera"]["MultiStream"].(map[string]any)["AVCaptureDeviceFormats"].(map[string]any)
	checkARKitFmt(t, backFmts, "1920x1440", 1920, 1440, "4096x3072")
	checkARKitFmt(t, backFmts, "1440x1080", 1440, 1080, "4096x3072")
	frontFmts := devs["Front Camera"]["MultiStream"].(map[string]any)["AVCaptureDeviceFormats"].(map[string]any)
	for _, k := range []string{"1920x1440", "1440x1080"} {
		if _, exists := frontFmts[k]; exists {
			t.Fatalf("Front Camera unexpectedly got ARKit format %s: %#v", k, frontFmts[k])
		}
	}

	// Case 2: Back 1920x1440 preserves existing native entry and marks MultiCamSupported=true.
	out, err = configureCameraProfile(
		makeProfile(nil, nil),
		map[string]cameraLens{"Back Camera": {Width: 1920, Height: 1440}},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	devs, _ = decode(out)
	backFmts = devs["Back Camera"]["MultiStream"].(map[string]any)["AVCaptureDeviceFormats"].(map[string]any)
	checkARKitFmt(t, backFmts, "1920x1440", 1920, 1440, "1920x1440")
	checkARKitFmt(t, backFmts, "1440x1080", 1440, 1080, "1920x1440")

	// Case 3: Back 1600x1200 adds only 1440x1080.
	out, err = configureCameraProfile(
		makeProfile(nil, nil),
		map[string]cameraLens{"Back Camera": {Width: 1600, Height: 1200}},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	devs, _ = decode(out)
	backFmts = devs["Back Camera"]["MultiStream"].(map[string]any)["AVCaptureDeviceFormats"].(map[string]any)
	checkARKitFmt(t, backFmts, "1440x1080", 1440, 1080, "1600x1200")
	if _, exists := backFmts["1920x1440"]; exists {
		t.Fatalf("1600x1200 unexpectedly got 1920x1440: %#v", backFmts["1920x1440"])
	}

	// Case 4: Back 640x480 adds neither.
	out, err = configureCameraProfile(
		makeProfile(nil, nil),
		map[string]cameraLens{"Back Camera": {Width: 640, Height: 480}},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	devs, _ = decode(out)
	backFmts = devs["Back Camera"]["MultiStream"].(map[string]any)["AVCaptureDeviceFormats"].(map[string]any)
	for _, k := range []string{"1920x1440", "1440x1080"} {
		if _, exists := backFmts[k]; exists {
			t.Fatalf("640x480 unexpectedly got %s: %#v", k, backFmts[k])
		}
	}

	// Case 5: 60 fps capable back camera exposes 60 fps on video formats/High60 while keeping
	// photo and ARKit formats at 30 fps; a 30 fps front camera stays capped at 30 fps.
	src60 := func() []byte {
		back := map[string]any{
			"uniqueName": "Back Camera",
			"MultiStream": map[string]any{
				"AVCaptureSessionPresets": map[string]any{
					"Common":                          map[string]any{},
					"AVCaptureSessionPresetPhoto":     map[string]any{},
					"AVCaptureSessionPresetHigh":      map[string]any{},
					"AVCaptureSessionPresetHigh60":    map[string]any{},
					"AVCaptureSessionPreset1920x1080": map[string]any{},
					"AVCaptureSessionPreset3840x2160": map[string]any{},
				},
			},
		}
		front := map[string]any{
			"uniqueName": "Front Camera",
			"MultiStream": map[string]any{
				"AVCaptureSessionPresets": map[string]any{
					"Common":                          map[string]any{},
					"AVCaptureSessionPresetPhoto":     map[string]any{},
					"AVCaptureSessionPresetHigh60":    map[string]any{},
					"AVCaptureSessionPreset1920x1080": map[string]any{},
				},
			},
		}
		b, err := plist.Marshal(map[string]any{"AVCaptureDevices": []any{back, front}}, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}()
	out, err = configureCameraProfile(
		src60,
		map[string]cameraLens{
			"Back Camera":  {Width: 4096, Height: 3072, MaxFrameRate: 60},
			"Front Camera": {Width: 3264, Height: 2448, MaxFrameRate: 30},
		},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	devs, _ = decode(out)
	backMS := devs["Back Camera"]["MultiStream"].(map[string]any)
	backStream := backMS["FigCaptureStreamFormats"].(map[string]any)["4096x3072"].(map[string]any)
	if backStream["MaxFrameRate"] != uint64(60) {
		t.Fatalf("Back FigCaptureStreamFormats MaxFrameRate = %#v, want 60", backStream["MaxFrameRate"])
	}
	backFmts = backMS["AVCaptureDeviceFormats"].(map[string]any)
	for _, k := range []string{"720p30", "1920x1080", "3840x2160"} {
		if backFmts[k].(map[string]any)["MaxFrameRateOverride"] != uint64(60) {
			t.Fatalf("Back format %s MaxFrameRateOverride = %#v, want 60", k, backFmts[k])
		}
	}
	if backFmts["4096x3072"].(map[string]any)["MaxFrameRateOverride"] != uint64(30) {
		t.Fatalf("Back photo format should stay 30 fps: %#v", backFmts["4096x3072"])
	}
	checkARKitFmt(t, backFmts, "1920x1440", 1920, 1440, "4096x3072")
	backPresets := backMS["AVCaptureSessionPresets"].(map[string]any)
	if backPresets["AVCaptureSessionPresetHigh60"].(map[string]any)["MaxFrameRate"] != uint64(60) {
		t.Fatalf("High60 preset MaxFrameRate = %#v, want 60", backPresets["AVCaptureSessionPresetHigh60"])
	}
	if backPresets["AVCaptureSessionPreset1920x1080"].(map[string]any)["MaxFrameRate"] != uint64(30) {
		t.Fatalf("1080p default preset should stay 30 fps: %#v", backPresets["AVCaptureSessionPreset1920x1080"])
	}
	if backPresets["AVCaptureSessionPreset3840x2160"].(map[string]any)["MaxFrameRate"] != uint64(30) {
		t.Fatalf("4K default preset should stay 30 fps: %#v", backPresets["AVCaptureSessionPreset3840x2160"])
	}
	frontMS := devs["Front Camera"]["MultiStream"].(map[string]any)
	frontStream := frontMS["FigCaptureStreamFormats"].(map[string]any)["3264x2448"].(map[string]any)
	if frontStream["MaxFrameRate"] != uint64(30) {
		t.Fatalf("Front FigCaptureStreamFormats MaxFrameRate = %#v, want 30", frontStream["MaxFrameRate"])
	}
	if frontMS["AVCaptureSessionPresets"].(map[string]any)["AVCaptureSessionPresetHigh60"].(map[string]any)["MaxFrameRate"] != uint64(30) {
		t.Fatalf("Front High60 preset should stay 30 fps when lens max is 30")
	}
}

// An iPhone Duo's root carries its own board's profile (V68) and no D27 one: the
// camera command configures that profile and copies it to the D27 path the provider
// reads, and a second boot still starts from the board profile's original, not from
// the D27 copy the first boot made.
func TestCameraBoardProfile(t *testing.T) {
	root := t.TempDir()
	profilePath := filepath.Join(root, "System/Library/PrivateFrameworks/CMCapture.framework/V68/AVCaptureSession.plist")
	if err := os.MkdirAll(filepath.Dir(profilePath), 0755); err != nil {
		t.Fatal(err)
	}
	var devices []any
	for _, name := range []string{"Back Camera", "Front Camera"} {
		devices = append(devices, map[string]any{"uniqueName": name, "MultiStream": map[string]any{"AVCaptureSessionPresets": map[string]any{"Common": map[string]any{}, "Photo": map[string]any{}, "Video": map[string]any{}}}})
	}
	if err := writePlist(profilePath, map[string]any{"AVCaptureDevices": devices}); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "DeviceTree")
	if err := os.WriteFile(tree, tinyTree(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := installRegistry(root, tree); err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "provider")
	caps := filepath.Join(t.TempDir(), "caps.json")
	if err := os.WriteFile(module, []byte("provider"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(caps, []byte(`{"Back Camera":{"width":4096,"height":3072},"Front Camera":{"width":3264,"height":2448}}`), 0644); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	for boot := 0; boot < 2; boot++ {
		if err := cameraCmd([]string{root, module, caps}); err != nil {
			t.Fatalf("boot %d: %v", boot, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(root, "System/Library/MediaCapture/ISP.mediacapture")); err != nil || string(got) != "provider" {
		t.Fatalf("provider = %q, error %v", got, err)
	}
	configured, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(filepath.Join(root, cameraProfile))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(configured, copied) {
		t.Fatal("the D27 copy differs from the board profile")
	}
	if saved, err := os.ReadFile(profilePath + ".idroid-original"); err != nil || !bytes.Equal(original, saved) {
		t.Fatalf("original board profile not kept: error %v", err)
	}
	var got map[string]any
	if _, err := plist.Unmarshal(configured, &got); err != nil {
		t.Fatal(err)
	}
	if len(got["AVCaptureDevices"].([]any)) != 2 {
		t.Fatal("configured board profile lost a camera")
	}
}

// Where CMCapture.framework carries several boards' profiles, the root's own
// board (the identity's target_type, else its board V68AP, else the machine's
// known board) is the one configured, never the first directory in name
// order; without an identity naming a board, several candidates are an error.
func TestCameraProfileSelectionBoardIdentity(t *testing.T) {
	root := t.TempDir()
	framework := filepath.Join(root, "System/Library/PrivateFrameworks/CMCapture.framework")
	for _, board := range []string{"A00", "V68"} {
		if err := os.MkdirAll(filepath.Join(framework, board), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(framework, board, "AVCaptureSession.plist"), []byte(board), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := selectCameraProfile(root); err == nil ||
		!strings.Contains(err.Error(), "A00") || !strings.Contains(err.Error(), "V68") {
		t.Fatalf("without an identity, selection error = %v, want the candidates named", err)
	}
	dir := filepath.Join(root, registryDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, identity := range []string{
		"machine=iPhone19,4\nboard=V68AP\ntarget_type=V68\n",
		"machine=iPhone19,4\nboard=V68AP\ntarget_type=\n",
		"machine=iPhone19,4\nboard=\ntarget_type=\n",
		"machine=iPhone19,4\nboard=V68AP\ntarget_type=V68\nos_build=24B91034\n",
		"machine=iPhone19,4\nboard=V68AP\ntarget_type=V68\nos_build=other\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, identityFile), []byte(identity), 0644); err != nil {
			t.Fatal(err)
		}
		choice, err := selectCameraProfile(root)
		if err != nil || choice.board != "V68" || choice.path != filepath.Join(framework, "V68", "AVCaptureSession.plist") {
			t.Fatalf("identity %q: choice = %+v, error %v, want V68's profile", identity, choice, err)
		}
		if choice.duoPreview != strings.Contains(identity, "os_build=24B91034\n") {
			t.Fatalf("identity %q: Duo preview eligibility = %t", identity, choice.duoPreview)
		}
	}
	// An identity naming a board the framework does not carry is an error
	// naming the candidates, not a fall back to another board.
	if err := os.WriteFile(filepath.Join(dir, identityFile),
		[]byte("machine=iPhone19,4\nboard=V68AP\ntarget_type=V68\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(framework, "V68")); err != nil {
		t.Fatal(err)
	}
	if _, err := selectCameraProfile(root); err == nil || !strings.Contains(err.Error(), "A00") {
		t.Fatalf("with the V68 profile missing, selection error = %v, want the candidates named", err)
	}
}

// A Duo root whose framework also carries an iPad's J310 profile and the D27
// copy an earlier boot made: both boots configure the V68 profile from its
// .idroid-original, refresh the D27 copy from it, and leave J310 alone. The
// D27 copy is poisoned between boots: a boot that read it as its source, or
// settled on J310, would fail or leave it poisoned.
func TestCameraDuoProfileAmongCandidates(t *testing.T) {
	root := t.TempDir()
	framework := filepath.Join(root, "System/Library/PrivateFrameworks/CMCapture.framework")
	profile := func(board string, names ...string) string {
		path := filepath.Join(framework, board, "AVCaptureSession.plist")
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		var devices []any
		for _, name := range names {
			devices = append(devices, map[string]any{"uniqueName": name, "MultiStream": map[string]any{
				"AVCaptureSessionPresets": map[string]any{"Common": map[string]any{}, "Photo": map[string]any{}, "Video": map[string]any{}}}})
		}
		if err := writePlist(path, map[string]any{"AVCaptureDevices": devices}); err != nil {
			t.Fatal(err)
		}
		return path
	}
	v68 := profile("V68", "Back Camera", "Front Camera")
	j310 := profile("J310", "Back Camera", "Front Ultra Wide Camera")
	d27 := filepath.Join(root, cameraProfile)
	if err := os.MkdirAll(filepath.Dir(d27), 0755); err != nil {
		t.Fatal(err)
	}
	read := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	v68Original, j310Original := read(v68), read(j310)
	tree := filepath.Join(t.TempDir(), "DeviceTree")
	if err := os.WriteFile(tree, tinyTree(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := installRegistry(root, tree); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, registryDir, identityFile),
		[]byte("machine=iPhone19,4\nboard=V68AP\ntarget_type=V68\n"), 0644); err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "provider")
	caps := filepath.Join(t.TempDir(), "caps.json")
	if err := os.WriteFile(module, []byte("provider"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(caps,
		[]byte(`{"Back Camera":{"width":4096,"height":3072},"Front Camera":{"width":3264,"height":2448}}`), 0644); err != nil {
		t.Fatal(err)
	}
	for boot := 0; boot < 2; boot++ {
		if err := os.WriteFile(d27, []byte("old D27 copy, not a plist"), 0644); err != nil {
			t.Fatal(err)
		}
		want := []byte(fmt.Sprintf("provider revision %d", boot))
		if err := os.WriteFile(module, want, 0644); err != nil {
			t.Fatal(err)
		}
		if err := cameraCmd([]string{root, module, caps}); err != nil {
			t.Fatalf("boot %d: %v", boot, err)
		}
		for _, path := range []string{"System/Library/MediaCapture/ISP.mediacapture", duoCameraProvider} {
			if !bytes.Equal(read(filepath.Join(root, path)), want) {
				t.Fatalf("boot %d: %s provider differs from current module", boot, path)
			}
		}
		if !bytes.Equal(read(v68+".idroid-original"), v68Original) {
			t.Fatalf("boot %d: the V68 original was not kept", boot)
		}
		if !bytes.Equal(read(d27), read(v68)) {
			t.Fatalf("boot %d: the D27 copy is not the configured V68 profile", boot)
		}
		if !bytes.Equal(read(j310), j310Original) {
			t.Fatalf("boot %d: the J310 profile was overwritten", boot)
		}
		if _, err := os.Stat(j310 + ".idroid-original"); !os.IsNotExist(err) {
			t.Fatalf("boot %d: a J310 original was made, so J310 was the source", boot)
		}
	}

	// Force the private write to fail even when the test runs as root.
	standard := filepath.Join(root, "System/Library/MediaCapture/ISP.mediacapture")
	alternate := filepath.Join(root, duoCameraProvider)
	before, beforeProfile := read(standard), read(v68)
	if err := os.Remove(alternate); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(alternate, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(module, []byte("provider revision 2"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := cameraCmd([]string{root, module, caps}); err == nil || !strings.Contains(err.Error(), "staging Duo camera provider") {
		t.Fatalf("expected a staging failure, got %v", err)
	}
	if !bytes.Equal(read(standard), before) || !bytes.Equal(read(v68), beforeProfile) || !bytes.Equal(read(d27), beforeProfile) {
		t.Fatal("a failed private upgrade changed the working provider or profiles")
	}
}

// Several board profiles and no identity naming one (or an identity naming a
// board that is not there): the command fails naming the candidates and
// overwrites nothing, so the previous boot's camera files stay usable.
func TestCameraAmbiguousProfileOverwritesNothing(t *testing.T) {
	for _, identity := range []string{"", "machine=iPhone19,4\nboard=V68AP\ntarget_type=V68\n"} {
		root := t.TempDir()
		framework := filepath.Join(root, "System/Library/PrivateFrameworks/CMCapture.framework")
		var paths []string
		for _, board := range []string{"J310", "V68"} {
			path := filepath.Join(framework, board, "AVCaptureSession.plist")
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(board+" profile"), 0644); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, path)
		}
		if identity != "" {
			// The identity names V68; take its profile away so only J310 (and
			// no D27 copy) remains for it to wrongly fall back to.
			if err := os.RemoveAll(filepath.Join(framework, "V68")); err != nil {
				t.Fatal(err)
			}
			paths = paths[:1]
			dir := filepath.Join(root, registryDir)
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, identityFile), []byte(identity), 0644); err != nil {
				t.Fatal(err)
			}
		}
		module := filepath.Join(t.TempDir(), "provider")
		caps := filepath.Join(t.TempDir(), "caps.json")
		if err := os.WriteFile(module, []byte("provider"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(caps, []byte(`{"Back Camera":{"width":4096,"height":3072}}`), 0644); err != nil {
			t.Fatal(err)
		}
		err := cameraCmd([]string{root, module, caps})
		if err == nil || !strings.Contains(err.Error(), "J310") {
			t.Fatalf("identity %q: error = %v, want the candidates named", identity, err)
		}
		for _, path := range paths {
			b, err := os.ReadFile(path)
			if err != nil || !strings.HasSuffix(string(b), " profile") {
				t.Fatalf("identity %q: %s = %q, error %v: overwritten", identity, path, b, err)
			}
			if _, err := os.Stat(path + ".idroid-original"); !os.IsNotExist(err) {
				t.Fatalf("identity %q: an original was made beside %s", identity, path)
			}
		}
		if _, err := os.Stat(filepath.Join(root, "System/Library/MediaCapture/ISP.mediacapture")); !os.IsNotExist(err) {
			t.Fatalf("identity %q: the provider was installed despite the ambiguity", identity)
		}
	}
}

// A Duo's V68 profile as the 1502 boot logged it: 12 devices, no
// "Front Camera" (only front metadata devices), against a 3-lens
// inventory. The two back lenses must configure and the front lens be
// skipped, not fail the whole profile and leave the provider uninstalled.
func TestCameraPartialMatchV68(t *testing.T) {
	names := []string{"Back Camera", "Back Ultra Wide Camera", "Back Dual Wide Camera",
		"Inner Ultra Wide Camera", "Outer Ultra Wide Camera", "Omaha Ultra Wide Camera",
		"Inner Wide Camera", "Outer Wide Camera", "Omaha Wide Camera",
		"Front Ultra Wide Metadata Camera", "Reno Front Ultra Wide Metadata Camera", "Microphone"}
	var devices []any
	for _, name := range names {
		device := map[string]any{"uniqueName": name}
		if name != "Microphone" {
			device["MultiStream"] = map[string]any{"AVCaptureSessionPresets": map[string]any{
				"Common": map[string]any{}, "Photo": map[string]any{}, "Video": map[string]any{}}}
		}
		devices = append(devices, device)
	}
	source, err := plist.Marshal(map[string]any{"AVCaptureDevices": devices}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	lenses := map[string]cameraLens{
		"Back Camera":   {Width: 4096, Height: 3072},
		ultraWideCamera: {Width: 4096, Height: 3072},
		"Front Camera":  {Width: 2304, Height: 1728},
	}
	out, err := configureCameraProfile(source, lenses, true)
	if err != nil {
		t.Fatalf("2 of 3 matched must configure, got %v", err)
	}
	var got struct{ AVCaptureDevices []map[string]any }
	if _, err := plist.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.AVCaptureDevices) != 3 {
		t.Fatalf("%d devices, want the 2 back lenses and the microphone: %v",
			len(got.AVCaptureDevices), got.AVCaptureDevices)
	}
	want := []struct {
		name   string
		stream uint64
		port   string
	}{
		{"Back Camera", 5, "PortTypeBack"},
		{ultraWideCamera, 6, "PortTypeBackSuperWide"},
	}
	for i, w := range want {
		d := got.AVCaptureDevices[i]
		if d["uniqueName"] != w.name || d["iDroidStream"] != w.stream || d["iDroidPortType"] != w.port {
			t.Fatalf("device %d = %v, want %s stream %d %s", i, d, w.name, w.stream, w.port)
		}
		fig := d["MultiStream"].(map[string]any)["FigCaptureStreamFormats"].(map[string]any)
		if len(fig) != 1 {
			t.Fatalf("%s carries %d FigCaptureStreamFormats, want exactly 1", w.name, len(fig))
		}
	}
	if got.AVCaptureDevices[2]["uniqueName"] != "Microphone" {
		t.Fatalf("third device = %v, want the microphone, not a renamed metadata camera",
			got.AVCaptureDevices[2]["uniqueName"])
	}
	for _, d := range got.AVCaptureDevices {
		if strings.Contains(d["uniqueName"].(string), "Metadata") {
			t.Fatalf("metadata device was mapped onto a lens: %v", d["uniqueName"])
		}
	}
}

// Zero usable streams still fails, naming each skipped lens and why; a
// lens whose device has no presets is skipped while the others configure.
func TestCameraPartialMatchZeroAndNoPresets(t *testing.T) {
	profile := func(devices ...any) []byte {
		b, err := plist.Marshal(map[string]any{"AVCaptureDevices": devices}, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	withPresets := func(name string) map[string]any {
		return map[string]any{"uniqueName": name, "MultiStream": map[string]any{
			"AVCaptureSessionPresets": map[string]any{"Common": map[string]any{}, "Photo": map[string]any{}}}}
	}
	lens := cameraLens{Width: 1280, Height: 720}
	// Only metadata/virtual devices and a microphone: nothing usable.
	_, err := configureCameraProfile(profile(
		map[string]any{"uniqueName": "Front Ultra Wide Metadata Camera"},
		map[string]any{"uniqueName": "Back Dual Wide Camera"},
		map[string]any{"uniqueName": "Microphone"},
	), map[string]cameraLens{"Back Camera": lens, "Front Camera": lens}, true)
	if err == nil || !strings.Contains(err.Error(), "0 of 2 matched") ||
		!strings.Contains(err.Error(), `"Back Camera" (no profile device maps to this lens)`) ||
		!strings.Contains(err.Error(), `"Front Camera" (no profile device maps to this lens)`) {
		t.Fatalf("zero match error = %v, want both lenses named with reasons", err)
	}
	// The back device has no presets; the front lens still configures.
	out, err := configureCameraProfile(profile(
		map[string]any{"uniqueName": "Back Camera"},
		withPresets("Front Camera"),
	), map[string]cameraLens{"Back Camera": lens, "Front Camera": lens}, false)
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ AVCaptureDevices []map[string]any }
	if _, err := plist.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.AVCaptureDevices) != 1 || got.AVCaptureDevices[0]["uniqueName"] != "Front Camera" {
		t.Fatalf("devices = %v, want only the front camera", got.AVCaptureDevices)
	}
}

// A configure failure (zero match) writes nothing: the previous boot's
// board profile, its D27 copy and the installed provider stay as they were.
func TestCameraZeroMatchKeepsPreviousConfig(t *testing.T) {
	root := t.TempDir()
	framework := filepath.Join(root, "System/Library/PrivateFrameworks/CMCapture.framework")
	board := filepath.Join(framework, "V68", "AVCaptureSession.plist")
	if err := os.MkdirAll(filepath.Dir(board), 0755); err != nil {
		t.Fatal(err)
	}
	// The board profile's original matches no inventory lens.
	if err := writePlist(board+".idroid-original", map[string]any{"AVCaptureDevices": []any{
		map[string]any{"uniqueName": "Front Ultra Wide Metadata Camera"},
		map[string]any{"uniqueName": "Microphone"},
	}}); err != nil {
		t.Fatal(err)
	}
	previous := map[string]string{
		board:                              "previous configured V68 profile",
		filepath.Join(root, cameraProfile): "previous D27 copy",
		filepath.Join(root, "System/Library/MediaCapture/ISP.mediacapture"): "previous provider",
		filepath.Join(root, duoCameraProvider):                              "previous Duo provider",
	}
	for path, contents := range previous {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	module := filepath.Join(t.TempDir(), "provider")
	caps := filepath.Join(t.TempDir(), "caps.json")
	if err := os.WriteFile(module, []byte("new provider"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(caps, []byte(`{"Front Camera":{"width":2304,"height":1728}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := cameraCmd([]string{root, module, caps, "-microphone"}); err == nil ||
		!strings.Contains(err.Error(), "0 of 1 matched") {
		t.Fatalf("cameraCmd error = %v, want a zero-match failure", err)
	}
	for path, contents := range previous {
		b, err := os.ReadFile(path)
		if err != nil || string(b) != contents {
			t.Fatalf("%s = %q, error %v: the previous configuration was overwritten", path, b, err)
		}
	}
}

func TestProviderSlices(t *testing.T) {
	thin := func(subtype uint32) []byte {
		b := make([]byte, 32)
		b[0], b[1], b[2], b[3] = 0xCF, 0xFA, 0xED, 0xFE
		b[4], b[7] = 0x0C, 0x01 // CPU_TYPE_ARM64, little-endian
		b[8] = byte(subtype)
		b[11] = 0x80 // CPU_SUBTYPE_MASK capability bit, as arm64e carries
		return b
	}
	if got := providerSlices(thin(2)); !reflect.DeepEqual(got, []string{"arm64e"}) {
		t.Fatalf("thin arm64e = %v", got)
	}
	if got := providerSlices(thin(12)); !reflect.DeepEqual(got, []string{"arm64e_x1"}) {
		t.Fatalf("thin arm64e_x1 = %v", got)
	}
	fat := []byte{0xCA, 0xFE, 0xBA, 0xBE, 0, 0, 0, 2}
	for _, subtype := range []uint32{2, 12} {
		entry := make([]byte, 20)
		entry[0], entry[3] = 0x01, 0x0C // CPU_TYPE_ARM64, big-endian
		entry[7] = byte(subtype)
		fat = append(fat, entry...)
	}
	if got := providerSlices(fat); !reflect.DeepEqual(got, []string{"arm64e", "arm64e_x1"}) {
		t.Fatalf("fat = %v", got)
	}
	if got := providerSlices([]byte("new provider")); len(got) != 1 ||
		!strings.Contains(got[0], "not a Mach-O") {
		t.Fatalf("not Mach-O = %v", got)
	}
}

func TestProviderLogLines(t *testing.T) {
	// The shipped pre-1502 binary's strings: create/open/stopped only, so a
	// guest log without module-loaded says nothing about the load.
	old := []byte("camera-provider create %d\x00camera-provider open\x00" +
		"camera-provider stopped after %d frames\x00")
	if got := providerLogLines(old); !reflect.DeepEqual(got,
		[]string{"create", "open", "stopped"}) {
		t.Fatalf("old provider = %v", got)
	}
	rebuilt := []byte("camera-provider module loaded\x00" +
		"camera-provider ISPCaptureDeviceCreate entered\x00" +
		"camera-provider open %s ok (fd %d)\x00" +
		"camera-provider stopped after %d frames\x00")
	if got := providerLogLines(rebuilt); !reflect.DeepEqual(got,
		[]string{"open", "stopped", "module-loaded", "create-entered"}) {
		t.Fatalf("rebuilt provider = %v", got)
	}
	if got := providerLogLines([]byte("new provider")); len(got) != 0 {
		t.Fatalf("unknown provider = %v", got)
	}
}

func TestCameraV68RearInventory(t *testing.T) {
	lens := cameraLens{Width: 4096, Height: 3072}
	lenses := map[string]cameraLens{"Back Camera": lens, ultraWideCamera: lens, "Front Camera": lens}
	for _, tt := range []struct {
		back, mic bool
		want      string
	}{
		{true, true, "Back Camera,Back Ultra Wide Camera,Microphone"},
		{true, false, "Back Camera,Back Ultra Wide Camera"},
		{false, false, ultraWideCamera},
	} {
		var devices []any
		for _, name := range []string{"Back Camera", ultraWideCamera, "Microphone"} {
			if name == "Back Camera" && !tt.back {
				continue
			}
			devices = append(devices, map[string]any{"uniqueName": name, "MultiStream": map[string]any{
				"AVCaptureSessionPresets": map[string]any{"Photo": map[string]any{}}}})
		}
		src, err := plist.Marshal(map[string]any{"AVCaptureDevices": devices}, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		out, err := configureCameraProfile(src, lenses, tt.mic)
		if err != nil {
			t.Fatal(err)
		}
		var got struct{ AVCaptureDevices []map[string]any }
		if _, err = plist.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, d := range got.AVCaptureDevices {
			names = append(names, d["uniqueName"].(string))
			if d["uniqueName"] == "Back Camera" && d["iDroidStream"] != uint64(5) {
				t.Fatal(d)
			}
		}
		if strings.Join(names, ",") != tt.want || len(lenses) != 3 {
			t.Fatalf("%+v got %v", tt, names)
		}
	}
}
