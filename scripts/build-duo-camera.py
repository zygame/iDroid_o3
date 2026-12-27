#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Build the Duo adapters alongside an existing ISP on a host without Xcode."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
SOURCES = {"preview": "DuoPreview.c", "camera-view": "DuoCameraView.c"}

# Just the runtime symbols used by our C code. The loader resolves them on iOS.
IMPORTS = {
    "System": ("libSystem.B", "dyld_stub_binder _strcmp _dlsym _dispatch_time __dispatch_main_q "
               "_dispatch_after_f _memcpy _memset ___stack_chk_guard ___stack_chk_fail"),
    "objc": ("libobjc.A", "_objc_msgSend _objc_lookUpClass _sel_registerName _object_getClass "
             "_class_getInstanceMethod _method_getImplementation _method_getTypeEncoding _class_replaceMethod "
             "_class_getName _objc_retain _objc_getAssociatedObject _objc_setAssociatedObject "
             "_objc_sync_enter _objc_sync_exit _objc_autoreleasePoolPush _objc_autoreleasePoolPop"),
}


def build(ndk, dest, tmp):
    tool, = (ndk / "toolchains/llvm/prebuilt").glob("*/bin")
    for lib, (name, symbols) in IMPORTS.items():
        (tmp / f"lib{lib}.tbd").write_text(
            "--- !tapi-tbd\ntbd-version: 4\ntargets: [ arm64e-ios ]\n"
            f"install-name: '/usr/lib/{name}.dylib'\nexports:\n  - targets: [ arm64e-ios ]\n"
            f"    symbols: [ {', '.join(symbols.split())} ]\n...\n", encoding="ascii")

    # Build for the host even when the caller uses Go to cross-compile fwprep.
    host = dict(os.environ, CGO_ENABLED="0")
    goroot, host["GOOS"], host["GOARCH"] = subprocess.check_output(
        ["go", "env", "GOROOT", "GOHOSTOS", "GOHOSTARCH"], text=True).splitlines()
    overlay = tmp / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {
        str(Path(goroot) / "src/cmd/duocamera/main.go"): str(ROOT / "scripts/duo-camera-link.go")
    }}), encoding="utf-8")
    signer = tmp / ("camera-link.exe" if os.name == "nt" else "camera-link")
    subprocess.run(["go", "build", f"-overlay={overlay}", "-o", signer, "cmd/duocamera"],
                   env=host, check=True)
    for name, source in SOURCES.items():
        obj = tmp / f"duo-{name}.o"
        subprocess.run([tool / "clang", "-target", "arm64e-apple-ios16.0", "-Oz", "-Wall", "-Wextra",
                        "-Werror", "-ffreestanding", "-c", ROOT / "guest/camera" / source, "-o", obj], check=True)
        subprocess.run([tool / "ld.lld", "-flavor", "darwin", "-arch", "arm64e", "-platform_version", "ios",
                        "16.0", "16.0", "-dylib", "-install_name", f"/usr/libexec/idroid-duo-{name}.dylib",
                        "-adhoc_codesign", "-o", tmp / f"duo-{name}.linked", obj, "-L", tmp, "-lSystem", "-lobjc"],
                       check=True)
        subprocess.run([signer, name], cwd=tmp, check=True)
    dest.mkdir(parents=True, exist_ok=True)
    for name in SOURCES:
        shutil.copy2(tmp / f"idroid-duo-{name}.dylib", dest)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ndk", type=Path, default=os.environ.get("ANDROID_NDK"),
                        required=not os.environ.get("ANDROID_NDK"))
    parser.add_argument("--out", type=Path, default=ROOT / "build/camera")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as work:
        build(args.ndk.resolve(), args.out.resolve(), Path(work).resolve())
