# Camera2 capture on the D27 guest

Build the arm64e guest provider with `scripts/build-camera.sh` before
`scripts/build-apk.sh`. The APK carries the provider. Before booting a new or
existing firmware root, the app enumerates front and rear Camera2 YUV outputs.
fwprep configures the D27 capture profile from that root, installs the provider
and publishes its IOKit services. The app keeps the profile found on first setup alongside the
configured file so later upgrades can regenerate either lens. It selects JPEG
when the guest user has not previously chosen an encoding. A first camera request prompts for
Android camera access.

The bridge sends NV12 preview and still buffers over a local socket. If Camera2
rejects the paired streams, it uses preview frames for still capture. During a
socket write, the bridge keeps just the most recent waiting preview. Still
images are delivered in order. Frame-rate updates cross the stream control socket
as `[3, minFps, maxFps]` so video capture can switch Camera2's
`CONTROL_AE_TARGET_FPS_RANGE` up to 60 fps on capable devices while keeping
default 30 fps behavior for photo and 30 fps video modes.

The guest viewfinder skips closely spaced late frames at the preview sink,
downstream of the recording branch. It converts NV12 to BGRA with vImage for
BT.601 and BT.709 and falls back to VideoToolbox for other matrices or if
conversion fails. Check preview latency during and after recording, then
inspect the saved frame timestamps separately.

On a foreground device, close the guest Camera and run
`python3 spikes/camera/test-stream.py --package dev.idroid.panel` to exercise
the two Android streams and reopen the first available lens.

## Hardware AVC recording

For H.264 camera recordings the ISP registers a local VideoToolbox encoder (`encoder.m`, which
[screen mirroring](../airplay/README.md) uses as well, for HEVC).
It opens camera socket mode 8 through `/dev/idroid-camera-encoder`. Android
selects a hardware AVC encoder on API 29 or later by its advertised format,
dimensions and NV12 support. A black test frame must produce output without
lookahead. Its SPS and PPS configure the guest format, and the first real
frame requests a new keyframe. If setup fails, VideoToolbox can select the
original software encoder. An error after recording starts is reported to
the session so the movie does not mix two encoders' parameter sets.

The encoder accepts up to six outstanding frames so the first replies can
arrive while the capture graph drains. During hardware setup and the next
three continuous frames, the capture pool can grow from six to eighteen
buffers on demand at 30 fps (or thirty-two buffers at 60 fps). This gives the
synchronous codec probe ~400–500 ms headroom before the provider starts dropping
input. The guest supplies the
sample timestamps and drains the queue before completing the recording.
The bridge pairs replies with frames in submission order. A failed transfer
or invalid reply ends the session and reports the error for the remaining
frames and the final drain. Pausing the activity keeps the session open.
Closing the camera link disconnects all encoder sessions.

Run `python3 spikes/camera/test-encoder.py --package dev.idroid.panel` with
the app in front to test two hardware sessions of each codec, keyframes and chroma order
without opening either lens, and the bit rate of the HEVC one. The first session pauses for longer than the
socket handshake timeout before sending the final frame.

## Video zoom

On D27, CameraUI assumes a combined rear camera and reapplies a 2×
conversion when rebuilding the capture graph. CameraZoom.m loads only
in the system Camera app and uses a 1× conversion for the separate wide
stream published by fwprep.

CameraZoom.m also forwards rear `AVCaptureFigVideoDevice` zoom changes over
`/dev/idroid-camera-zoom` (`camera.sock` mode 10) to Android Camera2's
`CONTROL_ZOOM_RATIO` (scaled relative to the active lens baseline, such as 0.6× for
ultra-wide). Mode 10 opens with a 4-byte max-zoom handshake so unsupported devices keep
iOS digital zoom and requests above the host limit retain only the residual digital crop.
Timed ramps step exponentially on a dedicated background queue and honor cancellation.

With the phone stationary, switch Video from 720p to 4K and back at
30 fps. Check both the framing and the zoom label at 1×, then repeat
at a manually selected zoom. Changing frame rate should also preserve zoom.

## Duo preview on Xiaomi 18 Fold

On lhasa with V68 / 24B91034, a working ISP can publish two rear devices
without Camera ever connecting to a video stream. The front video presets
live in separate board files. For the measured 4096×3072 rear and 2304×1728
front inventory, fwprep validates one of those files and publishes the two
1920×1440 preview streams, 5 and 7. The reduced profile omits the dedicated
ultra-wide stream, multi-camera modes, 4K, flash, torch and autofocus flags.
Camera2's saved inventory is unchanged.

Rebuild ikernel and the APK (including fwprep). With Xcode, run
`scripts/build-camera.sh` before packaging. When using a prebuilt ISP and
CameraZoom, `scripts/build-apk.sh` builds the missing pair with Python 3, Go
and NDK 29. Custom packagers can run
`python3 scripts/build-duo-camera.py --ndk "$ANDROID_NDK"` and include
`build/camera/idroid-duo-{preview,camera-view}.dylib` under `assets/duo-camera/`.
Keep the ISP in `assets/camera/` and CameraZoom in `assets/daemons/`.

Test a normal GPU boot with camera enabled and no custom arguments.
Check `fwprep-camera.log` for fresh inventory and streams 5 and 7, then
`ikernel.log` for the private provider request with `preview=1` and an
executable mapping. In Camera switch rear → front → rear. Check for both
`guest stream connected` and `first frame sent to the guest` in
`iDroidCamera` for each switch. Visually check the live image as well.
The front adapter handles a silent preview stitcher after frames arrive.
In Photo mode, switch to the front camera on the cover, then unfold and
fold again. Check that the preview stays upright and fills the viewfinder
without stretching. Switch back to the rear camera and check its framing
and angle on each display. Check camera release on exit.

On the measured V68 profile the front fallback delivers a 1864×1398 sample.
Camera can size the image queue for a larger stitched output and reset its
transform after layout. The view adapter keeps the queue's rotation and
mirror signs and applies the extra uniform scale to the clipped preview's
sublayers. Filling the viewfinder can crop the edges of the preview.
The adjustment does not change the capture or recording outputs.
