# SPDX-License-Identifier: GPL-3.0-or-later
import importlib.util
import tempfile
import unittest
from pathlib import Path
from zipfile import ZipFile

SCRIPT = Path(__file__).resolve().parents[2] / "scripts/check-o3-apk.py"
spec = importlib.util.spec_from_file_location("o3_apk", SCRIPT)
o3 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(o3)


class ReleasePayloadTest(unittest.TestCase):
    def test_release_guards(self):
        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp)
            stage = build / "apk"
            revision = "a" * 40
            files = {entry: build / path for entry, path in o3.INPUTS.items()}
            files.update({entry: stage / entry for entry in o3.STAGED})
            self.assertIn("guest-daemon/idroid-daemon", "\n".join(o3.check(build)))
            self.assertIn("android/ikernel", "\n".join(o3.check(build)))
            for path in list(files.values()) + [build / p for p in o3.PREBUILD_INPUTS]:
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(path.name.encode())
            self.assertFalse(o3.check(build))
            with ZipFile(stage / "base.apk", "w") as apk:
                for entry, path in files.items():
                    apk.write(path, entry)
                apk.writestr("assets/revision.txt", revision + "\n")
            self.assertFalse(o3.check(build, revision))
            files["lib/arm64-v8a/libikernel.so"].write_bytes(b"stripped-other")
            self.assertIn("libikernel.so differs", "\n".join(o3.check(build, revision)))
            files["lib/arm64-v8a/libikernel.so"].write_bytes(b"libikernel.so")
            files["assets/daemons/idroid-daemon"].write_bytes(b"other daemon")
            self.assertIn("differs", o3.check(build, revision)[0])
            with ZipFile(stage / "base.apk", "w") as apk:
                apk.writestr("assets/revision.txt", revision + "-dirty")
                apk.writestr("assets/hooks-ios/SystemHook-idroid.dylib", b"")
            errors = "\n".join(o3.check(build, revision))
            for item in ("SystemHook", "idroid-duo-preview", "ISP.mediacapture", "libgpuhost", "libikernel", "revision.txt"):
                self.assertIn(item, errors)
