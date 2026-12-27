# SPDX-License-Identifier: GPL-3.0-or-later
"""The V68 provider is scoped to the one measured capture service."""
from pathlib import Path
import os
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class DuoCamera(unittest.TestCase):
    def test_selection(self):
        harness = r"""
#include <cassert>
#include "kernel/duo_camera.h"
using namespace idroid::duo_camera;
int main() {
    constexpr auto model = "iPhone19,4", build = "24B91034";
    const char* vars[] = {"TERM=xterm", "DYLD_INSERT_LIBRARIES=/custom"};
    assert(eligible(kDaemon, model, build, true, nullptr, 0));
    assert(eligible(kDaemon, model, build, true, vars, 1));
    assert(!eligible(kDaemon, model, build, true, vars, 2));
    assert(!eligible(kDaemon, model, build, false, vars, 1));
    assert(!eligible("/usr/local/bin/cameracaptured", model, build, true, vars, 1));
    assert(!eligible("/Applications/Camera.app/Camera", model, build, true, vars, 1));
    assert(!eligible(kDaemon, "iPhone14,7", build, true, vars, 1));
    assert(!eligible(kDaemon, model, "different", true, vars, 1));
    assert(provider_path("/system/root/System/Library/MediaCapture/ISP.mediacapture"));
    assert(provider_path("/system/root/usr/libexec/idroid-camera/ISP.mediacapture"));
    assert(!provider_path("/tmp/ISP.mediacapture"));
    assert(!provider_path("/usr/libexec/idroid-camera/ISP.mediacapture.old"));
}
"""
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / ("duo-camera.exe" if os.name == "nt" else "duo-camera")
            subprocess.run([os.environ.get("CXX", "c++"), "-std=c++20", "-I", ROOT,
                            "-x", "c++", "-", "-o", binary], input=harness, text=True, check=True)
            subprocess.run([binary], check=True)

    def test_install_path(self):
        # Both language implementations have to agree even if the directory moves.
        src = (ROOT / 'tools/fwprep/camera.go').read_text(encoding="utf-8")
        header = (ROOT / 'kernel/duo_camera.h').read_text(encoding="utf-8")
        path = src.split('const duoCameraProvider = "', 1)[1].split('"', 1)[0]
        self.assertIn('kProvider[] = "/' + path + '"', header)


if __name__ == "__main__":
    unittest.main()
