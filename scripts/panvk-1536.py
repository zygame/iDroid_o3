"""Repack the verified 1536 APK or check the signed result against it."""
import re
import sys
from pathlib import Path
from zipfile import ZipFile

root = Path("work/src/panvk/driver")
lib = "lib/arm64-v8a/libvulkan_panfrost.so"
notice = "assets/NOTICES.txt"
signature = re.compile(r"META-INF/([^/]+\.(SF|RSA|DSA|EC)|MANIFEST.MF)", re.I)


def entries(apk):
    names = [n for n in apk.namelist() if not signature.fullmatch(n)]
    if len(names) != len(set(names)):
        raise ValueError("duplicate APK entry")
    return names


with ZipFile("base.apk") as base:
    names = entries(base)
    driver = (root / "build-android/libvulkan_panfrost.so").read_bytes()
    if not driver.startswith(b"\x7fELF") or driver == base.read(lib):
        raise ValueError("invalid or unchanged PanVK")
    notices = base.read(notice) + b"\n== Replacement PanVK (freefrank/mali-g2-panvk)\n"
    notices += (root / "android/NOTICE.txt").read_bytes()
    changes = {lib: driver, notice: notices}
    if len(sys.argv) == 1:
        with ZipFile("unsigned.apk", "w") as out:
            for name in names:
                info = base.getinfo(name)
                data = changes[name] if name in changes else base.read(name)
                info.extra = b""
                out.writestr(info, data)
    else:
        with ZipFile(sys.argv[1]) as signed:
            if set(entries(signed)) != set(names):
                raise ValueError("APK file list changed")
            for name in names:
                if signed.read(name) != (changes[name] if name in changes else base.read(name)):
                    raise ValueError(name)
            print("Verified", len(names), "APK entries")
