// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"io"
	"os"
	"path/filepath"

	"github.com/blacktop/go-plist"
)

// V68 (24B91034) describes the two sides as references to separate
// DeviceInfoBase files. CameraLink publishes a single front-facing source
// in the inventory and opens that same logical Camera2 lens on stream 7.
// Use one validated set of preset names. Do not copy iPhone-specific
// rotations, depth modes, crop geometry, flash or image processing into it.
var duoFrontBases = []struct{ name, file string }{
	{"Outer Wide Camera", "BostonFrontWideCamera-DeviceInfoBase.plist"},
	{"Inner Wide Camera", "RenoFrontWideCamera-DeviceInfoBase.plist"},
	{"Outer Ultra Wide Camera", "BostonFrontUltraWideCamera-DeviceInfoBase.plist"},
	{"Inner Ultra Wide Camera", "RenoFrontUltraWideCamera-DeviceInfoBase.plist"},
}

func duoFrontCamera(dir string, devices []any) map[string]any {
	if dir == "" {
		return nil
	}
	for _, entry := range devices {
		d, _ := entry.(map[string]any)
		if d["uniqueName"] == "Front Camera" {
			return nil
		}
	}
	for _, candidate := range duoFrontBases {
		for _, entry := range devices {
			d, _ := entry.(map[string]any)
			if d["uniqueName"] != candidate.name || d["deviceInfoBase"] != candidate.file {
				continue
			}
			// Only join an allowlisted constant. No untrusted plist path.
			base := readDuoFrontBase(filepath.Join(dir, candidate.file))
			if base == nil {
				break
			}
			cameraLogf("front video template %q from %s; using one logical Camera2 lens", candidate.name, candidate.file)
			return base
		}
	}
	cameraLogf("no usable Duo front video template; keeping matching rear lenses")
	return nil
}

func readDuoFrontBase(path string) map[string]any {
	const limit = 512 << 10
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > limit {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) != st.Size() {
		return nil
	}
	var base map[string]any
	if _, err = plist.Unmarshal(b, &base); err != nil || base["mediaType"] != "vide" {
		return nil
	}
	multi, _ := base["MultiStream"].(map[string]any)
	presets, _ := multi["AVCaptureSessionPresets"].(map[string]any)
	formats, _ := multi["AVCaptureDeviceFormats"].(map[string]any)
	fig, _ := multi["FigCaptureStreamFormats"].(map[string]any)
	if len(formats) == 0 || len(fig) == 0 || len(presets) == 0 {
		return nil
	}
	for _, name := range []string{"AVCaptureSessionPresetHigh", "AVCaptureSessionPresetPhoto"} {
		preset := presets[name]
		// Both Duo bases make High an alias of the 1920x1080 entry.
		// Validate the named entry instead of assuming every value is a dictionary.
		if alias, ok := preset.(string); ok {
			preset = presets[alias]
		}
		if _, ok := preset.(map[string]any); !ok {
			return nil
		}
	}
	sensor := false
	for _, entry := range fig {
		fmt, _ := entry.(map[string]any)
		w, okW := plistInt(fmt["SensorWidth"])
		h, okH := plistInt(fmt["SensorHeight"])
		if okW && okH && w > 0 && h > 0 {
			sensor = true
			break
		}
	}
	if !sensor {
		return nil
	}
	clean := map[string]any{}
	for key := range presets {
		clean[key] = map[string]any{}
	}
	return map[string]any{
		"uniqueName": "Front Camera", "mediaType": "vide", "hasFlash": false, "hasTorch": false,
		"MultiStream": map[string]any{"AVCaptureSessionPresets": clean},
	}
}

// Match both Camera2 preview outputs instead of resampling every frame.
const duoSensorWidth, duoSensorHeight = 1920, 1440

// Only opt in with the observed wide and front Camera2 inventory on lhasa.
func useDuoBasicCamera(host string, lenses map[string]cameraLens, devices []any) bool {
	back, front := lenses["Back Camera"], lenses["Front Camera"]
	if host != "lhasa" || back.Width != 4096 || back.Height != 3072 ||
		front.Width != 2304 || front.Height != 1728 {
		return false
	}
	for _, entry := range devices {
		dev, _ := entry.(map[string]any)
		if dev["uniqueName"] != "Back Camera" {
			continue
		}
		multi, _ := dev["MultiStream"].(map[string]any)
		presets, _ := multi["AVCaptureSessionPresets"].(map[string]any)
		if len(presets) != 0 {
			return true
		}
	}
	return false
}

// A larger sensor alone does not make V68's multi-camera graph work:
// Camera can fail to start before the first Camera2 open. Keep the profile
// to the two real streams and do not claim unbridged ISP capabilities.
func basicDuoDevice(name string, dev, presets map[string]any) map[string]any {
	delete(presets, "AVCaptureSessionPresetPhoto2592x1936")
	delete(presets, "AVCaptureSessionPreset3840x2160")
	return map[string]any{
		"mediaType": "vide", "uniqueName": name, "MultiStream": dev["MultiStream"],
		"hasFlash": false, "hasTorch": false, "hasAutoFocus": false,
		"smoothAutoFocusSupported": false, "stillImageNoiseReductionAndFusionScheme": 0,
		"iDroidLensProperties": dev["iDroidLensProperties"], "iDroidStream": dev["iDroidStream"],
		"iDroidPortType": dev["iDroidPortType"],
	}
}

func trimDuoCameraEffects(common map[string]any) {
	for _, key := range []string{
		"DepthDataDeliveryConfigurations", "SupportedSemanticSegmentationMatteURNs",
		"PreviewRegistrationType", "PreviewRegistrationExcludeStaticComponentFromAlignmentShiftsEnabled",
	} {
		delete(common, key)
	}
	for _, key := range []string{"SmartStyleRenderingVersion", "SubjectRelightingPreviewVersion", "TextureStyleRenderingVersion"} {
		common[key] = 0
	}
	for _, key := range []string{
		"CinematicVideoWithoutEmbeddedDepthSupported", "LensSmudgeDetectionSupported",
		"VideoStabilizationAdaptiveOverscanSupported", "flashMitigationRequired",
		"singleFrameHighlightRecoverySupported", "lowlightSingleFrameHighlightRecoverySupported",
		"wideColorSupported", "HEVCPreferred",
	} {
		common[key] = false
	}
}
