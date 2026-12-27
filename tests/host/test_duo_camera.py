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
#include <fstream>
#include <string>
#include "kernel/duo_camera.h"
using namespace idroid::duo_camera;
int main(int argc, char** argv) {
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

    assert(preview_enabled("1", "iPhone19,4", "V68", "24B91034", true));
    assert(preview_enabled("1", "iPhone19,4", "v68", "24B91034", true));
    assert(!preview_enabled(nullptr, "iPhone19,4", "V68", "24B91034", true));
    assert(!preview_enabled("0", "iPhone19,4", "V68", "24B91034", true));
    assert(!preview_enabled("1", "iPhone19,4", "D27", "24B91034", true));
    assert(!preview_enabled("1", "iPhone19,4", "V68", "24B156", true));
    assert(!preview_enabled("1", "iPhone14,7", "V68", "24B91034", true));
    assert(!preview_enabled("1", "iPhone19,4", "V68", "24B91034", false));

    assert(argc == 3);
    const char *standard = argv[1], *alternate = argv[2];
    auto write = [](const char* path, const std::string& data) {
        std::ofstream out(path, std::ios::binary);
        out << data;
        out.close();
        assert(out);
    };
    assert(!prepared("1", standard, alternate));
    write(standard, "");
    write(alternate, "");
    assert(!prepared("1", standard, alternate));
    std::string module(8193, 'a');
    write(standard, module);
    write(alternate, module);
    assert(prepared("1", standard, alternate));
    assert(prepared(nullptr, standard, alternate));
    assert(!prepared("0", standard, alternate));  // two matching copies from last boot
    assert(!prepared("", standard, alternate));
    module.back() = 'b';
    write(alternate, module);
    assert(!prepared("1", standard, alternate));
    assert(!prepared(nullptr, standard, alternate));
    module.pop_back();
    write(alternate, module);
    assert(!prepared("1", standard, alternate));
    assert(unlink(alternate) == 0);
    assert(symlink(standard, alternate) == 0);
    assert(!prepared("1", standard, alternate));
}
"""
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / ("duo-camera.exe" if os.name == "nt" else "duo-camera")
            subprocess.run([os.environ.get("CXX", "c++"), "-std=c++20", "-I", ROOT,
                            "-x", "c++", "-", "-o", binary], input=harness, text=True, check=True)
            subprocess.run([binary, Path(tmp) / "standard", Path(tmp) / "private"], check=True)

    def test_preview(self):
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / ("preview.exe" if os.name == "nt" else "preview")
            subprocess.run([os.environ.get("CXX", "c++"), "-std=c++20",
                            ROOT / "tests/host/duopreviewtest.cpp", "-o", binary], check=True)
            subprocess.run([binary], check=True)

    def test_install_path(self):
        # Both language implementations have to agree even if the directory moves.
        src = (ROOT / 'tools/fwprep/camera.go').read_text(encoding="utf-8")
        header = (ROOT / 'kernel/duo_camera.h').read_text(encoding="utf-8")
        path = src.split('const duoCameraProvider = "', 1)[1].split('"', 1)[0]
        self.assertIn('kProvider[] = "/' + path + '"', header)
        apple = (ROOT / 'scripts/build-camera.sh').read_text(encoding="utf-8")
        cross = (ROOT / 'scripts/build-duo-camera.py').read_text(encoding="utf-8")
        apk = (ROOT / 'scripts/build-apk.sh').read_text(encoding="utf-8")
        panel = (ROOT / 'app/src/dev/foldora/o3/GuestFiles.java').read_text(encoding="utf-8")
        self.assertIn("assets/duo-camera/", panel)
        self.assertIn("assets/duo-camera/", apk)
        for name in ("preview", "camera-view"):
            self.assertIn('"/usr/libexec/idroid-duo-' + name + '.dylib"', header)
            self.assertIn("adapter " + name + " ", apple)
            self.assertIn('"' + name + '": "Duo', cross)
            self.assertIn("idroid-duo-" + name + ".dylib", apk)


if __name__ == "__main__":
    unittest.main()
