#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
set -eu
cd "$(dirname "$0")/.."
out=build/camera/ISP.mediacapture
mkdir -p build/camera
# cameracaptured loads Core Media, CMCapture and CMCaptureDevice before the ISP factory.
build() {
    xcrun --sdk iphoneos clang -arch "$1" -miphoneos-version-min=16.0 -O2 \
        -dynamiclib -Wl,-not_for_dyld_shared_cache -fno-objc-arc -fno-objc-msgsend-selector-stubs -framework Foundation -framework CoreMedia -framework CoreVideo \
        -framework Accelerate -framework CoreFoundation -framework VideoToolbox -Wl,-U,_BWCMSampleBufferCreateCopyWithNewPixelBuffer \
        -Wl,-U,_CMBaseObjectGetDerivedStorage,-U,_CMDerivedObjectCreate \
        -Wl,-U,_FigCaptureDeviceGetClassID,-U,_FigCaptureStreamGetClassID \
        -Wl,-install_name,/System/Library/MediaCapture/ISP.mediacapture \
        guest/camera/provider.m guest/camera/preview-layer.m guest/camera/encoder.m -o "$2"
}
build arm64e "$out"
# An iPhone Duo's cameracaptured is arm64e_x1: give it a slice of its own where
# the SDK's clang knows that arch, so dyld there is not asked to load an arm64e
# library into an arm64e_x1 process. Where it does not, the arm64e provider
# above is what ships, as before.
if build arm64e_x1 "$out.x1" 2>/dev/null; then
    xcrun lipo -create "$out" "$out.x1" -output "$out.fat"
    mv "$out.fat" "$out"
    rm -f "$out.x1"
    echo "build-camera.sh: provider carries arm64e and arm64e_x1 slices"
else
    rm -f "$out.x1"
    echo "build-camera.sh: this SDK has no arm64e_x1: provider is arm64e only"
fi
codesign -fs - "$out"

zoom=build/camera/idroid-camera-zoom.dylib
xcrun --sdk iphoneos clang -arch arm64e -miphoneos-version-min=16.0 -O2 \
    -dynamiclib -fno-objc-msgsend-selector-stubs -framework Foundation \
    -install_name /usr/libexec/idroid-camera-zoom.dylib guest/camera/CameraZoom.m -o "$zoom"
codesign -fs - "$zoom"

# Keep separate install names: the capture service and Camera.app do not
# share a preview graph. These are plain C, using the Objective-C runtime.
adapter() {
    file="build/camera/idroid-duo-$1.dylib"
    xcrun --sdk iphoneos clang -arch arm64e -miphoneos-version-min=16.0 -Oz \
        -dynamiclib -ffreestanding -lobjc -framework Foundation \
        -install_name "/usr/libexec/idroid-duo-$1.dylib" "guest/camera/$2.c" -o "$file"
    codesign -fs - "$file"
}
adapter preview DuoPreview
adapter camera-view DuoCameraView
