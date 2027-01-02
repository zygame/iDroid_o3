# SPDX-License-Identifier: GPL-3.0-or-later
"""Check the O3 release payload before signing, including the staged stripped libraries."""

import argparse
import sys
from pathlib import Path
from zipfile import ZipFile

# Inputs copied directly from build/. The Duo adapters may instead be built
# during packaging, so check those against the staging directory below.
INPUTS = {
    "assets/daemons/idroid-daemon": "guest-daemon/idroid-daemon",
    "assets/daemons-tv/idroid-daemon": "guest-daemon/idroid-daemon-tvos",
    "assets/camera/ISP.mediacapture": "camera/ISP.mediacapture",
    "assets/daemons/idroid-camera-zoom.dylib": "camera/idroid-camera-zoom.dylib",
    "assets/gpu/reims-graphics.bundle/reims-graphics": "gpu/bundle/reims-graphics.bundle/reims-graphics",
    "lib/arm64-v8a/libidroid_vulkan.so": "gpu/driver/libidroid_vulkan.so",
}
for platform in ("ios", "tvos"):
    for hook in ("launchdhook-idroid.dylib", "SystemHook-idroid.dylib"):
        INPUTS[f"assets/hooks-{platform}/{hook}"] = f"guest-hooks/{platform}/{hook}"

PREBUILD_INPUTS = ("android/ikernel",)

STAGED = (
    "assets/duo-camera/idroid-duo-preview.dylib",
    "assets/duo-camera/idroid-duo-camera-view.dylib",
    "lib/arm64-v8a/libikernel.so",
    "lib/arm64-v8a/libgpuhost.so",
    "lib/arm64-v8a/libreims_vgpu.so",
    "lib/arm64-v8a/libreims_vgpu_compile.so",
    "lib/arm64-v8a/libfwprep.so",
    "lib/arm64-v8a/libidroidpanel.so",
)


def check(build, revision=None):
    files = {entry: build / path for entry, path in INPUTS.items()}
    if revision is None:
        required = list(files.values()) + [build / path for path in PREBUILD_INPUTS]
        return [f"missing or empty {path}" for path in required
                if not path.is_file() or not path.stat().st_size]
    stage = build / "apk"
    files.update({entry: stage / entry for entry in STAGED})
    errors = []
    with ZipFile(stage / "base.apk") as apk:
        names = apk.namelist()
        for entry, path in files.items():
            if names.count(entry) != 1 or apk.getinfo(entry).file_size == 0:
                errors.append(f"missing, empty or duplicate {entry}")
            elif not path.is_file() or apk.read(entry) != path.read_bytes():
                errors.append(f"{entry} differs from {path}")
        if names.count("assets/revision.txt") != 1 or apk.read("assets/revision.txt").strip() != revision.encode():
            errors.append("assets/revision.txt must match a clean HEAD")
    return errors


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--revision", help="check the assembled APK against HEAD and the build inputs")
    args = parser.parse_args()
    problems = check(Path("build"), args.revision)
    for problem in problems:
        print(f"build-apk.sh: {problem}", file=sys.stderr)
    sys.exit(bool(problems))
