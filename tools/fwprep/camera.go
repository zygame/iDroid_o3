// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blacktop/go-plist"
)

type cameraLens struct {
	Width, Height                       int
	MaxFrameRate                        int
	OpticalZoomMax                      float64
	PixelSize, FocalLength, LensFNumber *float64
	HasAutoFocus                        *bool
}

func lensMaxFrameRate(rate int) int {
	if rate >= 60 {
		return 60
	}
	return 30
}

// The phone's capture profile (board D27). The guest provider reads this path on every device.
const cameraProfile = "System/Library/PrivateFrameworks/CMCapture.framework/D27/AVCaptureSession.plist"

// The Duo caches the system ISP under the canonical name. Keep a second
// copy of our provider for cameracaptured's private load path (duo_camera.h).
const duoCameraProvider = "usr/libexec/idroid-camera/ISP.mediacapture"

// The iPad's (iPad14,1, board J310), which CMCapture itself reads there.
const padCameraProfile = "System/Library/PrivateFrameworks/CMCapture.framework/J310/AVCaptureSession.plist"

// cameraLogf is one line of the boot's fwprep-camera.log (GuestFiles.camera,
// collected by LogShare). A black guest camera is diagnosed from these lines:
// each stage of the preparation says what it found and what it did, so the last
// successful step is visible instead of silence.
func cameraLogf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "camera: "+format+"\n", args...)
}

// A board profile choice: the profile CMCapture itself reads in this root (the
// board's own directory under CMCapture.framework: J310 on an iPad, V68 on an
// iPhone Duo), which cameraCmd then also copies to the D27 path the provider
// reads, with the candidates it was chosen from and why.
type cameraProfileChoice struct {
	path       string
	board      string   // the directory chosen: V68, J310, D27, ...
	reason     string   // what named this board
	candidates []string // every board directory carrying a profile, D27 included
	identity   string   // the root identity's machine/board/target_type, or why none
	duoPreview bool     // the measured iPhone Duo firmware, never inferred from a directory alone
}

// The boards a machine's CMCapture profile is known to live under, where the
// identity's own board fields are missing: an iPhone Duo is V68AP/V68, the
// iPad's profile is J310's.
var cameraMachineBoards = map[string]string{
	"iPhone19,4": "V68",
	"iPad14,1":   "J310",
	"iPad14,2":   "J310",
}

// selectCameraProfile picks the board profile explicitly, never by directory
// order. The root's identity (fwprep's file beside the registry) names the
// board: target_type first (V68 on an iPhone Duo), then board (V68AP), then
// board without its AP suffix, then the machine's known board. A root whose
// identity names a board the framework has no profile for is an error, not a
// guess at another board's: the previous boot's ISP and D27 copy stay as they
// are. Without an identity naming a board (the phone's root has none), a sole
// non-D27 candidate is that board's (an iPad's J310, a Duo root made before
// identities), several are ambiguous and likewise an error, and none is the
// phone's native D27 profile. The D27 directory beside a board's is our own
// copy for the provider, never a candidate for the source.
func selectCameraProfile(root string) (cameraProfileChoice, error) {
	framework := filepath.Join(root, "System/Library/PrivateFrameworks/CMCapture.framework")
	choice := cameraProfileChoice{identity: "none"}
	entries, _ := os.ReadDir(framework) // sorted by name
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(framework, e.Name(), "AVCaptureSession.plist")); err == nil {
			choice.candidates = append(choice.candidates, e.Name())
		}
	}
	carries := func(board string) bool {
		for _, c := range choice.candidates {
			if c == board {
				return true
			}
		}
		return false
	}
	pick := func(board, reason string) cameraProfileChoice {
		choice.board, choice.reason = board, reason
		choice.path = filepath.Join(framework, board, "AVCaptureSession.plist")
		return choice
	}
	identity := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(root, registryDir, identityFile)); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				identity[k] = v
			}
		}
		choice.identity = fmt.Sprintf("machine=%s board=%s target_type=%s",
			identity["machine"], identity["board"], identity["target_type"])
		choice.duoPreview = identity["machine"] == "iPhone19,4" && identity["os_build"] == "24B91034" &&
			strings.EqualFold(identity["target_type"], "V68")
	} else if !os.IsNotExist(err) {
		choice.identity = "unreadable: " + err.Error()
	}
	// The boards the identity names, in the order they are trusted.
	var named []struct{ board, why string }
	seen := map[string]bool{}
	name := func(board, why string) {
		if board != "" && !strings.ContainsAny(board, "/\\") && !seen[board] {
			seen[board] = true
			named = append(named, struct{ board, why string }{board, why})
		}
	}
	name(identity["target_type"], "identity target_type")
	name(identity["board"], "identity board")
	name(strings.TrimSuffix(identity["board"], "AP"), "identity board without AP")
	name(cameraMachineBoards[identity["machine"]], "machine "+identity["machine"]+"'s known board")
	if len(named) > 0 {
		for _, n := range named {
			if carries(n.board) {
				return pick(n.board, n.why+"="+n.board), nil
			}
		}
		var boards []string
		for _, n := range named {
			boards = append(boards, n.board)
		}
		return choice, fmt.Errorf("identity (%s) names board %s but CMCapture.framework carries %s: "+
			"not configuring another board's profile, leaving the installed camera files as they are",
			choice.identity, strings.Join(boards, "/"), strings.Join(choice.candidates, ", "))
	}
	var boards []string
	for _, c := range choice.candidates {
		if c != "D27" {
			boards = append(boards, c)
		}
	}
	switch len(boards) {
	case 0:
		return pick("D27", "no board profile: the native D27 profile"), nil
	case 1:
		return pick(boards[0], "the only board profile, no identity naming a board"), nil
	default:
		return choice, fmt.Errorf("no identity naming a board and CMCapture.framework carries %s: "+
			"cannot tell which board this root is, not overwriting any of them",
			strings.Join(choice.candidates, ", "))
	}
}

// The lens names the app's inventory uses, and what the guest provider makes of each: the stream
// byte its open of the kernel's device sends the app (iDroidStream) and the Fig port type its
// stream answers (iDroidPortType). "Back Ultra Wide Camera" is the back camera at its widest zoom
// ratio (the app's CameraLink.widestZoom); its D27 device is the profile's ultra wide one.
const ultraWideCamera = "Back Ultra Wide Camera"

// An iPad's only front camera (Center Stage), which becomes the "Front Camera".
const padFrontCamera = "Front Ultra Wide Camera"

// The Duo's front devices reference separate board profiles. Only video
// devices with matching base files may supply the generic Camera2 front
// stream. Metadata and composite devices are never candidates.

var cameraLensKinds = map[string]struct {
	stream int
	port   string
}{
	"Back Camera":   {5, "PortTypeBack"},
	ultraWideCamera: {6, "PortTypeBackSuperWide"},
	"Front Camera":  {7, "PortTypeFront"},
}

// profileLensName is the inventory's name of the D27 profile device `unique`, or "" for none: the
// wide lenses by their own names, and the ultra wide one by any name that says so.
func profileLensName(unique string) string {
	switch unique {
	case "Back Camera", "Front Camera", ultraWideCamera:
		return unique
	}
	folded := strings.ToLower(strings.ReplaceAll(unique, " ", ""))
	if strings.HasPrefix(folded, "back") && (strings.Contains(folded, "ultrawide") || strings.Contains(folded, "superwide")) &&
		!strings.Contains(folded, "dual") && !strings.Contains(folded, "triple") {
		return ultraWideCamera
	}
	return ""
}

func cameraCmd(args []string) error {
	withMic := len(args) == 4 && args[3] == "-microphone"
	if len(args) != 3 && !withMic {
		return fmt.Errorf("camera needs ROOT PROVIDER CAPABILITIES.json [-microphone]")
	}
	var lenses map[string]cameraLens
	inventory, err := os.ReadFile(args[2])
	if err != nil {
		return err
	}
	if err := json.Unmarshal(inventory, &lenses); err != nil {
		return err
	}
	for name, lens := range lenses {
		if _, known := cameraLensKinds[name]; !known || lens.Width <= 0 || lens.Height <= 0 ||
			lens.Width > 4096 || lens.Height > 4096 || lens.Width*lens.Height > 4096*3072 || (lens.Width|lens.Height)&1 != 0 {
			return fmt.Errorf("unsupported camera %q geometry %dx%d", name, lens.Width, lens.Height)
		}
	}
	root := args[0]
	names := make([]string, 0, len(lenses))
	for name := range lenses {
		names = append(names, name)
	}
	sort.Strings(names)
	var inventoryNames []string
	for _, name := range names {
		inventoryNames = append(inventoryNames,
			fmt.Sprintf("%s %dx%d", name, lenses[name].Width, lenses[name].Height))
	}
	cameraLogf("inventory %d lenses: %s, microphone=%v", len(lenses),
		strings.Join(inventoryNames, ", "), withMic)
	// A root has its own board's profile (and, after this, our D27 copy of it).
	choice, err := selectCameraProfile(root)
	cameraLogf("profile candidates [%s], identity %s",
		strings.Join(choice.candidates, ", "), choice.identity)
	if err != nil {
		cameraLogf("profile selection failed: %v", err)
		return err
	}
	path := choice.path
	rel := func(p string) string { return strings.TrimPrefix(p, root+"/") }
	cameraLogf("profile selected %s (%s)", rel(path), choice.reason)
	logCameraDir("dir System/Library/MediaCapture", filepath.Join(root, "System/Library/MediaCapture"))
	logCameraDir("dir "+rel(filepath.Dir(path)), filepath.Dir(path))
	original := path + ".idroid-original"
	source, err := os.ReadFile(original)
	fromOriginal := err == nil
	if os.IsNotExist(err) {
		source, err = os.ReadFile(path)
		if err == nil {
			err = writeFileAtomic(original, source)
			if err == nil {
				cameraLogf("kept the board profile's original at %s (%d bytes)",
					rel(original), len(source))
			}
		}
	}
	if err != nil {
		cameraLogf("reading the %s profile source failed: %v", choice.board, err)
		return err
	}
	if fromOriginal {
		cameraLogf("configuring from %s (%d bytes), not from a configured copy",
			rel(original), len(source))
	}
	var duoDir string
	host := os.Getenv("IDROID_CAMERA_DEVICE")
	if choice.board == "V68" && choice.duoPreview {
		duoDir = filepath.Dir(choice.path)
	}
	profile, err := configureCameraProfileAt(source, lenses, withMic, duoDir, host)
	if err != nil {
		cameraLogf("configuring the %s profile failed: %v", choice.board, err)
		return err
	}
	module, err := os.ReadFile(args[1])
	if err != nil {
		cameraLogf("reading the camera provider failed: %v", err)
		return err
	}
	if len(module) == 0 {
		return fmt.Errorf("empty camera provider")
	}
	// Which slices the provider carries, against the board it is installed
	// for: a Duo's cameracaptured is arm64e_x1 and the provider built without
	// that SDK is arm64e only (scripts/build-camera.sh), so a black camera
	// there may be dyld refusing the slice before ISPCaptureDeviceCreate is
	// ever called. Say so here, where the bytes are in hand, instead of
	// leaving the guest log's silence to be read either way.
	slices := providerSlices(module)
	cameraLogf("provider slices: %s", strings.Join(slices, ", "))
	// Which of provider.m's log lines the installed bytes can even say: the
	// module-loaded and create-entry lines are source-only until the provider
	// is rebuilt with an iOS SDK, so their absence from a guest log is only
	// evidence where this says the binary carries them. The kernel keeps
	// cameracaptured's stderr and the provider's open/mmap either way.
	if lines := providerLogLines(module); len(lines) > 0 {
		cameraLogf("provider log lines in binary: %s", strings.Join(lines, ", "))
	} else {
		cameraLogf("provider log lines in binary: none of the known lines; " +
			"its silence in the guest log says nothing about being loaded")
	}
	if choice.board == "V68" && !slicesContain(slices, "arm64e_x1") {
		cameraLogf("provider has no arm64e_x1 slice for this V68 (arm64e_x1) guest: " +
			"whether its cameracaptured loads the arm64e slice is unverified")
	}
	// Stage the private copy first. A failed upgrade here must leave the
	// standard provider and its working profiles together. The kernel checks
	// both copies before requesting the private one.
	if choice.board == "V68" {
		alternate := filepath.Join(root, duoCameraProvider)
		if err = os.MkdirAll(filepath.Dir(alternate), 0755); err != nil {
			return fmt.Errorf("creating Duo camera directory: %w", err)
		}
		if err = writeCameraFile(alternate, module); err != nil {
			return fmt.Errorf("staging Duo camera provider: %w", err)
		}
		if err = verifyCameraFile("Duo private ISP provider", rel(alternate), alternate, module); err != nil {
			return err
		}
	}
	target := filepath.Join(root, "System/Library/MediaCapture/ISP.mediacapture")
	if err = os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	if err = writeCameraFile(target, module); err != nil {
		cameraLogf("installing the provider failed: %v", err)
		return err
	}
	if err = writeCameraFile(path, profile); err != nil {
		cameraLogf("writing the board profile failed (the provider is already installed): %v", err)
		return err
	}
	provided := filepath.Join(root, cameraProfile)
	if provided != path {
		if err = os.MkdirAll(filepath.Dir(provided), 0755); err != nil {
			return err
		}
		if err = writeCameraFile(provided, profile); err != nil {
			cameraLogf("writing the D27 copy failed (board profile and provider are in): %v", err)
			return err
		}
	}
	if err = defaultCameraEncoding(root); err != nil {
		return err
	}
	// The D27 guest selects robust panorama without a working robust processor.
	// Its high-resolution result then lacks CropRect and Camera crashes on stop.
	// Use the standard assembler for the bridged stream.
	if path == provided && lenses["Back Camera"].Width > 0 {
		if err = seedCameraPreference(root, "com.apple.act.plist", "robustPano.enable", false); err != nil {
			return err
		}
	}
	if err = publishCameraServices(filepath.Join(root, registryDir, registryFile)); err != nil {
		cameraLogf("publishing the camera services failed (profile and provider are in): %v", err)
		return err
	}
	// Each installed piece verified on its own line, read back from the root:
	// a preparation that half-failed used to leave an ISP in place with nothing
	// saying which of the board profile, its D27 copy, the provider and the
	// IOKit services actually landed.
	for _, check := range []struct {
		what string
		path string
		want []byte
	}{
		{"board profile " + choice.board, path, profile},
		{"D27 copy the provider reads", provided, profile},
		{"ISP provider", target, module},
	} {
		if err = verifyCameraFile(check.what, rel(check.path), check.path, check.want); err != nil {
			return err
		}
	}
	if err = verifyCameraServices(filepath.Join(root, registryDir, registryFile)); err != nil {
		return err
	}
	// Not "for <every inventory lens>": a partial match configures only the
	// lenses configureCameraProfile logged as streams, and naming the whole
	// inventory here would claim the skipped ones too.
	cameraLogf("profile %s configured (streams above), provider %d bytes installed, services published",
		rel(path), len(module))
	return nil
}

func logCameraDir(label, dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		cameraLogf("%s: unreadable (%v)", label, err)
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		names = append(names, name)
	}
	sort.Strings(names)
	note := ""
	if len(names) > 32 {
		note = fmt.Sprintf(", ... (+%d more)", len(names)-32)
		names = names[:32]
	}
	cameraLogf("%s: [%s%s]", label, strings.Join(names, ", "), note)
}

// providerSlices names the Mach-O slices of the camera provider by CPU
// subtype (arm64e is 2, arm64e_x1 is 12; identity.go), thin or fat. Anything
// unrecognised is named by its numbers rather than dropped: the log line is
// evidence about the exact bytes installed.
func providerSlices(module []byte) []string {
	name := func(cputype, subtype uint32) string {
		subtype &^= 0xFF000000 // CPU_SUBTYPE_MASK's capability bits
		switch {
		case cputype == 0x0100000C && subtype == 2:
			return "arm64e"
		case cputype == 0x0100000C && subtype == 12:
			return "arm64e_x1"
		case cputype == 0x0100000C && subtype == 0:
			return "arm64"
		default:
			return fmt.Sprintf("cputype %#x subtype %d", cputype, subtype)
		}
	}
	if len(module) >= 8 && binary.BigEndian.Uint32(module) == 0xCAFEBABE {
		var slices []string
		for i, n := 0, int(binary.BigEndian.Uint32(module[4:])); i < n; i++ {
			at := 8 + i*20
			if at+8 > len(module) {
				break
			}
			slices = append(slices, name(binary.BigEndian.Uint32(module[at:]),
				binary.BigEndian.Uint32(module[at+4:])))
		}
		if len(slices) > 0 {
			return slices
		}
		return []string{"fat header with no readable slices"}
	}
	if len(module) >= 12 && binary.LittleEndian.Uint32(module) == 0xFEEDFACF {
		return []string{name(binary.LittleEndian.Uint32(module[4:]),
			binary.LittleEndian.Uint32(module[8:]))}
	}
	return []string{fmt.Sprintf("not a Mach-O (%d bytes)", len(module))}
}

// providerLogLines names the guest/camera/provider.m log lines whose format
// strings the provider binary carries, oldest first: the pre-1502 binary
// says only create/open/stopped, a rebuilt one also module-loaded and the
// ISPCaptureDeviceCreate entry. A fat binary is scanned whole, so a line in
// either slice counts.
func providerLogLines(module []byte) []string {
	var lines []string
	for _, known := range []struct{ name, text string }{
		{"create", "camera-provider create %d"},
		{"open", "camera-provider open"},
		{"stopped", "camera-provider stopped after %d frames"},
		{"module-loaded", "camera-provider module loaded"},
		{"create-entered", "camera-provider ISPCaptureDeviceCreate entered"},
	} {
		if bytes.Contains(module, []byte(known.text)) {
			lines = append(lines, known.name)
		}
	}
	return lines
}

func slicesContain(slices []string, want string) bool {
	for _, s := range slices {
		if s == want {
			return true
		}
	}
	return false
}

// verifyCameraFile reads an installed camera file back and says whether it is
// the bytes this boot meant to install.
func verifyCameraFile(what, rel, path string, want []byte) error {
	got, err := os.ReadFile(path)
	if err != nil {
		cameraLogf("verify %s (%s): unreadable: %v", what, rel, err)
		return err
	}
	if !bytes.Equal(got, want) {
		cameraLogf("verify %s (%s): %d bytes on disk, want the %d just written",
			what, rel, len(got), len(want))
		return fmt.Errorf("%s at %s is not what was written", what, rel)
	}
	cameraLogf("verify %s (%s): ok, %d bytes", what, rel, len(got))
	return nil
}

// verifyCameraServices reads the registry back and says which of the camera
// services publishCameraServices meant to publish are in it.
func verifyCameraServices(path string) error {
	tree, err := readRegistry(path)
	if err != nil {
		cameraLogf("verify camera services: registry unreadable: %v", err)
		return err
	}
	want := map[string]bool{}
	for _, s := range cameraServices(&ids{}) {
		want[s.class] = false
	}
	_, children, _ := registryNodes(tree)
	for _, child := range children {
		platform, services, _ := registryNodes(child)
		if class, _ := platform.get("class"); class != vStr("AppleARMPE") {
			continue
		}
		for _, entry := range services {
			node, _, _ := registryNodes(entry)
			cls, _ := node.get("class")
			for class := range want {
				if cls == vStr(class) {
					want[class] = true
				}
			}
		}
	}
	var found, missing []string
	for class, ok := range want {
		if ok {
			found = append(found, class)
		} else {
			missing = append(missing, class)
		}
	}
	sort.Strings(found)
	sort.Strings(missing)
	if len(missing) > 0 {
		cameraLogf("verify camera services: published [%s], missing [%s]",
			strings.Join(found, ", "), strings.Join(missing, ", "))
		return fmt.Errorf("camera services missing from the registry: %s", strings.Join(missing, ", "))
	}
	cameraLogf("verify camera services: ok, published [%s]", strings.Join(found, ", "))
	return nil
}

func configureCameraProfile(source []byte, lenses map[string]cameraLens, withMic bool) ([]byte, error) {
	return configureCameraProfileAt(source, lenses, withMic, "", "")
}

func configureCameraProfileAt(source []byte, lenses map[string]cameraLens, withMic bool, duoDir, host string) ([]byte, error) {
	var profile map[string]any
	if _, err := plist.Unmarshal(source, &profile); err != nil {
		return nil, err
	}
	devices, _ := profile["AVCaptureDevices"].([]any)
	// The profile's devices under their raw uniqueNames, before any mapping:
	// on a board not seen before (a Duo's V68) these names are what
	// profileLensName has to match, and a name it does not know is a lens the
	// guest never gets a stream for.
	var carried []string
	for _, entry := range devices {
		device, _ := entry.(map[string]any)
		if unique, ok := device["uniqueName"].(string); ok {
			carried = append(carried, fmt.Sprintf("%q", unique))
		} else {
			carried = append(carried, fmt.Sprintf("<uniqueName %T>", device["uniqueName"]))
		}
	}
	cameraLogf("profile carries %d devices: %s", len(devices), strings.Join(carried, ", "))
	duoBasic := false
	if duoDir != "" && useDuoBasicCamera(host, lenses, devices) {
		if candidate := duoFrontCamera(duoDir, devices); candidate != nil {
			devices = append(devices, candidate)
			duoBasic = true
			cameraLogf("Duo preview: one rear and one front stream at %dx%d", duoSensorWidth, duoSensorHeight)
		}
	}
	var active []any
	var streams []string
	var configured []string
	var microphone map[string]any
	seen := map[string]bool{}
	// Why an inventory lens got no stream, where a profile device named it
	// but could not serve it. A lens no device maps to is filled in at the
	// end. One usable stream is enough to configure (a board whose profile
	// has no device for one lens — V68 has no "Front Camera" — must not lose
	// the lenses it does match, and with them the provider install); only
	// zero usable streams fails, before anything is written, so the
	// previous boot's profile and provider stay in place.
	skipped := map[string]string{}
	// The back camera's preset names, which the ultra wide device takes where it has none.
	backPresets := map[string]any{}
	hasFront := false
	for _, entry := range devices {
		device, _ := entry.(map[string]any)
		switch unique, _ := device["uniqueName"].(string); unique {
		case "Microphone":
			microphone = device
		case "Back Camera":
			multi, _ := device["MultiStream"].(map[string]any)
			backPresets, _ = multi["AVCaptureSessionPresets"].(map[string]any)
		case "Front Camera":
			hasFront = true
		}
	}
	for _, entry := range devices {
		device, _ := entry.(map[string]any)
		unique, _ := device["uniqueName"].(string)
		name := profileLensName(unique)
		if unique == padFrontCamera && !hasFront {
			// Presented as the phone's front camera: under its own name, with the phone's port
			// type, iPadOS never opened it.
			name = "Front Camera"
			device["uniqueName"] = name
		}
		lens, ok := lenses[name]
		if duoBasic && ok {
			if name == ultraWideCamera {
				skipped[name] = "Duo single rear stream"
				continue
			}
			lens.Width, lens.Height = duoSensorWidth, duoSensorHeight
		}
		if !ok || seen[name] {
			// Why this device makes no stream: the microphone is kept apart
			// below, a name profileLensName does not know is unmapped, a mapped
			// name with no inventory lens is a lens the host lacks, and a second
			// device for one lens is a duplicate.
			switch {
			case unique == "Microphone":
				cameraLogf("device %q: microphone, kept only with -microphone (now %v)", unique, withMic)
			case name == "":
				// The counts are the evidence a future mapping decision
				// needs: a metadata or virtual device that carries no
				// session presets or Fig formats of its own is not a
				// capture stream waiting for a name, and one that does
				// still needs its position/port fields checked before
				// it is renamed onto a lens.
				multi, _ := device["MultiStream"].(map[string]any)
				presets, _ := multi["AVCaptureSessionPresets"].(map[string]any)
				fig, _ := multi["FigCaptureStreamFormats"].(map[string]any)
				keys := make([]string, 0, len(device))
				for k := range device {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				keyNote := ""
				if len(keys) > 32 {
					keyNote = fmt.Sprintf(", ... (+%d more)", len(keys)-32)
					keys = keys[:32]
				}
				cameraLogf("device %q: skipped, no lens mapping for this uniqueName "+
					"(%d session presets, %d FigCaptureStreamFormats in this profile, keys=[%s%s])",
					unique, len(presets), len(fig), strings.Join(keys, ", "), keyNote)
			case seen[name]:
				cameraLogf("device %q: skipped, %q already has a stream", unique, name)
			default:
				cameraLogf("device %q -> %q: skipped, the inventory has no such lens", unique, name)
			}
			continue
		}
		if unique != name {
			cameraLogf("device %q -> %q", unique, name)
		}
		seen[name] = true
		// Camera2 delivers processed buffers. The provider has no Apple ISP lens
		// calibration, so the guest must not plan a second geometric correction pass.
		delete(device, "geometricDistortionCorrection")
		delete(device, "GeometricDistortionCorrectionExpandsImageDimensions")
		multi, _ := device["MultiStream"].(map[string]any)
		presets, _ := multi["AVCaptureSessionPresets"].(map[string]any)
		if len(presets) == 0 && name == ultraWideCamera {
			// D27's ultra wide device has no presets of its own (an S24 Ultra's firmware): it
			// takes the back camera's names, each set to this lens's own format below.
			presets = map[string]any{}
			for p := range backPresets {
				presets[p] = map[string]any{}
			}
		}
		if len(presets) == 0 {
			// This lens is left out, not the whole profile: another
			// device for the same lens later in the profile may still
			// serve it, and the other lenses configure regardless.
			cameraLogf("device %q -> %q: skipped, no session presets in this profile", unique, name)
			skipped[name] = fmt.Sprintf("profile device %q has no session presets", unique)
			delete(seen, name)
			continue
		}
		format := fmt.Sprintf("%dx%d", lens.Width, lens.Height)
		maxFPS := lensMaxFrameRate(lens.MaxFrameRate)
		video := format
		formats := map[string]any{"Common": map[string]any{}, format: map[string]any{
			"Width": lens.Width, "Height": lens.Height, "CaptureStreamFormat": format, "MaxFrameRateOverride": 30}}
		if lens.Width >= 1280 && lens.Height >= 720 {
			video = "720p30"
			formats[video] = map[string]any{"Width": 1280, "Height": 720, "CaptureStreamFormat": format, "MaxFrameRateOverride": maxFPS}
		}
		for p := range presets {
			if p == "Common" {
				continue
			}
			f := video
			presetMaxFPS := 30
			if strings.Contains(p, "Photo") {
				f = format
			} else {
				// Keep the physical stream across resolution changes, but give
				// each explicit preset its own output geometry (#2658, #3452).
				for _, size := range [][2]int{{640, 480}, {1920, 1080}, {3840, 2160}} {
					w, h := size[0], size[1]
					key := fmt.Sprintf("%dx%d", w, h)
					if strings.HasSuffix(p, key) && lens.Width >= w && lens.Height >= h {
						f = key
						formats[f] = map[string]any{"Width": w, "Height": h, "CaptureStreamFormat": format, "MaxFrameRateOverride": maxFPS}
						break
					}
				}
				if p == "AVCaptureSessionPresetHigh60" {
					presetMaxFPS = maxFPS
				}
			}
			presets[p] = map[string]any{"DeviceFormat": f, "MinFrameRate": 15, "MaxFrameRate": presetMaxFPS}
		}
		// ARKit world tracking selects a 4:3 MultiCam-capable back-camera format
		// (1920x1440 or 1440x1080 at 30 fps) from AVCaptureDeviceFormats.
		if name == "Back Camera" && !duoBasic {
			for _, size := range [][2]int{{1920, 1440}, {1440, 1080}} {
				w, h := size[0], size[1]
				if lens.Width < w || lens.Height < h {
					continue
				}
				key := fmt.Sprintf("%dx%d", w, h)
				if existing, ok := formats[key].(map[string]any); ok {
					existing["MultiCamSupported"] = true
				} else {
					formats[key] = map[string]any{
						"Width":                w,
						"Height":               h,
						"CaptureStreamFormat":  format,
						"MaxFrameRateOverride": 30,
						"MultiCamSupported":    true,
					}
				}
			}
		}
		if _, ok := device["visionDataDeliverySupported"]; ok {
			device["visionDataDeliverySupported"] = false
		}
		device["stillImageNoiseReductionAndFusionScheme"] = 0
		device["MultiStream"] = map[string]any{"AVCaptureSessionPresets": presets, "AVCaptureDeviceFormats": formats,
			"FigCaptureStreamFormats": map[string]any{format: map[string]any{"SensorWidth": lens.Width, "SensorHeight": lens.Height, "MaxFrameRate": maxFPS}}}
		if lens.HasAutoFocus != nil {
			device["hasAutoFocus"] = *lens.HasAutoFocus
			if !*lens.HasAutoFocus {
				device["smoothAutoFocusSupported"] = false
			}
		}
		props := map[string]any{}
		for key, value := range map[string]*float64{"PixelSize": lens.PixelSize, "FocalLength": lens.FocalLength, "LensFNumber": lens.LensFNumber} {
			if value != nil {
				props[key] = *value
			}
		}
		device["iDroidLensProperties"] = props
		// Presence opts the matching provider into the in-stream zoom protocol.
		// An older host would close the stream on an unknown control byte.
		delete(device, "iDroidOpticalZoomMax")
		if name != "Front Camera" && lens.OpticalZoomMax >= 1 && lens.OpticalZoomMax <= 128 {
			device["iDroidOpticalZoomMax"] = lens.OpticalZoomMax
		}
		kind := cameraLensKinds[name]
		device["iDroidStream"] = kind.stream
		device["iDroidPortType"] = kind.port
		if duoBasic {
			device = basicDuoDevice(name, device, presets)
		}
		active = append(active, device)
		configured = append(configured, name)
		delete(skipped, name)
		// The stream the guest provider will make of this device: its byte to
		// the app, its port type, and the format counts it checks (exactly one
		// FigCaptureStreamFormats entry, or it skips the lens).
		stream := fmt.Sprintf("%q stream %d %s %dx%d, 1 FigCaptureStreamFormat, %d device formats, %d presets",
			name, kind.stream, kind.port, lens.Width, lens.Height, len(formats), len(presets))
		streams = append(streams, stream)
		cameraLogf("device %q: %s", unique, stream)
	}
	// Partial match is a configuration, not a failure: every inventory lens
	// either has a stream above or is named here with why it was skipped.
	// Only zero usable streams fails (the microphone does not count), and
	// it fails here, before cameraCmd writes the profile or installs the
	// provider, so the previous boot's camera files stay usable.
	var unmatched []string
	names := make([]string, 0, len(lenses))
	for name := range lenses {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if seen[name] {
			continue
		}
		reason := skipped[name]
		if reason == "" {
			reason = "no profile device maps to this lens"
		}
		unmatched = append(unmatched, fmt.Sprintf("%q (%s)", name, reason))
	}
	if len(active) == 0 {
		return nil, fmt.Errorf("no matching profile for the available lenses (0 of %d matched): "+
			"skipped %s; profile carries %s",
			len(lenses), strings.Join(unmatched, ", "), strings.Join(carried, ", "))
	}
	if len(unmatched) > 0 {
		cameraLogf("partial match: configured %d of %d lenses [%s]; skipped %s",
			len(active), len(lenses), strings.Join(configured, ", "), strings.Join(unmatched, ", "))
	} else {
		cameraLogf("full match: configured %d of %d lenses [%s]",
			len(active), len(lenses), strings.Join(configured, ", "))
	}
	cameraLogf("configured %d streams: %s", len(streams), strings.Join(streams, "; "))
	// Camera needs the firmware audio presets to create its AVCaptureDeviceInput.
	// With no HAL input, advertising it stalls video capture at audio session startup.
	if withMic && microphone != nil {
		active = append(active, microphone)
	}
	profile["AVCaptureDevices"] = active
	// Trim the firmware's large initial camera memory pools and turn off Apple-ISP/Neural
	// effects (Portrait blur/lighting, SemanticRendering, SoftISP, SmartCamera) that the
	// Camera2 NV12 passthrough never uses, so cameracaptured fits alongside iOS on 8 GB
	// phones without pinning hundreds of megabytes or prewarming unused compute shaders.
	if common, ok := profile["AVCaptureDeviceCommonSettings"].(map[string]any); ok {
		if duoBasic {
			trimDuoCameraEffects(common)
		}
		if _, ok := common["initialMemoryPoolSizeDistributionsMB"].(map[string]any); ok {
			common["initialMemoryPoolSizeDistributionsMB"] = map[string]any{
				"Default": 8, "RealTime": 24, "WriteCombine": 4,
			}
		}
		for _, k := range []string{
			"BackgroundBlurSupported", "BackgroundReplacementSupported",
			"ReactionEffectsSupported", "StudioLightingSupported",
			"smartCameraSupported", "softISPSupported",
			"livePhotoVitalityScoringSupported", "objectDetectionSupported",
			"faceTrackingSupported", "visionDataDeliverySupported",
		} {
			if _, ok := common[k]; ok {
				common[k] = false
			}
		}
		for _, k := range []string{"SemanticRenderingVersion", "SWFRVersion", "DCProcessorVersion"} {
			if _, ok := common[k]; ok {
				common[k] = 0
			}
		}
	}
	return plist.Marshal(profile, plist.BinaryFormat)
}

func writeCameraFile(path string, data []byte) error {
	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return writeFileAtomic(path, data)
}

// The D27 software capture path can encode JPEG. Only seed the default when
// the guest user has not already selected a capture format.
func defaultCameraEncoding(root string) error {
	return seedCameraPreference(root, "com.apple.camera.plist", "CAMUserPreferenceCaptureEncodingBehavior", 1)
}

func seedCameraPreference(root, file, key string, value any) error {
	path := filepath.Join(root, "private/var/mobile/Library/Preferences", file)
	prefs := map[string]any{}
	raw, err := os.ReadFile(path)
	if err == nil {
		if _, err = plist.Unmarshal(raw, &prefs); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, ok := prefs[key]; ok {
		return nil
	}
	prefs[key] = value
	if key == "CAMUserPreferenceCaptureEncodingBehavior" {
		// CameraUI otherwise migrates Most Compatible back to High Efficiency
		// on first launch, requesting a file type the software encoder lacks.
		prefs["CAMUserPreferenceDidPerformSpatialOverCaptureHighEfficiencyUpgrade"] = true
	}
	out, err := plist.Marshal(prefs, plist.BinaryFormat)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return writeFileAtomic(path, out)
}

func publishCameraServices(path string) error {
	tree, err := readRegistry(path)
	if err != nil {
		return err
	}
	_, children, _ := registryNodes(tree)
	for _, child := range children {
		platform, services, _ := registryNodes(child)
		class, _ := platform.get("class")
		if class != vStr("AppleARMPE") {
			continue
		}
		ids := &ids{maxRegistryID(tree) + 1}
		for _, s := range cameraServices(ids) {
			idx := -1
			for i, entry := range services {
				node, _, _ := registryNodes(entry)
				cls, _ := node.get("class")
				if cls == vStr(s.class) {
					id, _ := node.get("id")
					v, ok := id.(vNum)
					if !ok {
						return fmt.Errorf("invalid %s service ID", s.class)
					}
					s.id = uint64(v)
					idx = i
					break
				}
			}
			if idx < 0 {
				services = append(services, nodeValue(s))
			} else {
				services[idx] = nodeValue(s)
			}
		}
		platform.set("children", services)
		return writeCameraFile(path, serializeRegistry(tree))
	}
	return fmt.Errorf("camera registry has no AppleARMPE")
}
