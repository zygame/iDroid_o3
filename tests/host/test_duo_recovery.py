# SPDX-License-Identifier: GPL-3.0-or-later
"""Exercise the Duo cadence and virtual camera branches without device frameworks."""
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class DuoRecovery(unittest.TestCase):
    def test_cadence(self):
        source = (ROOT / 'app/src/dev/idroid/panel/MainActivity.java').read_text()
        start = source.index('static int fasterCadence(')
        method = source[start:source.index('\n    }', start) + 6]
        with tempfile.TemporaryDirectory() as temp:
            java = Path(temp) / 'Cadence.java'
            java.write_text('class Cadence {\n' + method + """
    public static void main(String[] args) {
        assert fasterCadence(8333333, 8333334, 120, 60, 120) == 120;
        assert fasterCadence(11111110, 11111113, 120, 60, 120) == 90;
        assert fasterCadence(8333333, 8333334, 120, 120, 120) == 0;
        assert fasterCadence(8333333, 8333334, 90, 60, 120) == 0;
        assert fasterCadence(8333333, 8333334, 120, 60, 90) == 0;
        assert fasterCadence(8333333, 11111111, 120, 60, 120) == 0;
        assert fasterCadence(0, 8333334, 120, 60, 120) == 0;
        assert fasterCadence(16666666, 16666667, 120, 60, 120) == 0;
    }
}
""")
            subprocess.run(['javac', str(java)], check=True)
            subprocess.run(['java', '-ea', '-cp', temp, 'Cadence'], check=True)

    def test_camera_probe(self):
        source = (ROOT / 'kernel/iokit.cpp').read_text()
        end = source.index('// The compositor queries IOSurface transaction lists')
        start = source.rindex('if (!strcmp(g_exe_path, "/usr/libexec/cameracaptured")', 0, end)
        harness = """
#include <atomic>
#include <cassert>
#include <cstring>
#include <cstdint>
#include <span>
#include <string>
struct Node { std::string name = "iDroidCamera", socket; } g_nodes[1];
struct Connection { unsigned node = 0, type = 42; } cn;
namespace identity {
struct Model { const char* machine = "iPhone19,4"; const char* os_build = "24B91034"; };
Model& get() { static Model model; return model; }
}
const char* g_exe_path = "/usr/libexec/cameracaptured";
bool conforms(Node&, const char*) { return true; }
void logf(const char*, ...) {}
bool run(unsigned scalar_out = 0, unsigned selector = 3, bool async = false,
         unsigned input_count = 1, unsigned inband_out = 0,
         unsigned ool_in_size = 0, unsigned ool_out = 0) {
    std::string cls = "AppleCamera", inband;
    auto method_reply = [&](const void* data, unsigned size, std::span<const uint64_t> values) {
        assert(!data && !size && values.size() == scalar_out);
        if (scalar_out) assert(values[0] == 0);
    };
""" + source[start:end] + """
    return false;
}
int main() {
    assert(run() && !run(1));
    for (unsigned sel : {34, 35, 89}) {
        assert(run(1, sel, false, 0));
        assert(!run(0, sel, false, 0) && !run(2, sel, false, 0));
        assert(!run(1, sel, true, 0) && !run(1, sel, false, 1));
        assert(!run(1, sel, false, 0, 1) && !run(1, sel, false, 0, 0, 0, 8));
    }
    assert(run(0, 4, false, 0) && !run(1, 4, false, 0));
    assert(!run(1, 88, false, 0) && !run(0, 3, true) && !run(0, 3, false, 0));
    assert(!run(2) && !run(1, 4) && !run(1, 3, true) && !run(1, 3, false, 0));
    assert(!run(0, 3, false, 1, 4) && !run(0, 3, false, 1, 0, 8));
    assert(!run(0, 3, false, 1, 0, 0, 8));
    cn.type = 41; assert(!run()); cn.type = 42;
    g_nodes[0].socket = "custom"; assert(!run()); g_nodes[0].socket.clear();
    g_nodes[0].name = "other"; assert(!run()); g_nodes[0].name = "iDroidCamera";
    identity::get().os_build = "other"; assert(!run()); identity::get().os_build = "24B91034";
    identity::get().machine = "iPhone14,7"; assert(!run()); identity::get().machine = "iPhone19,4";
    g_exe_path = "other"; assert(!run());
}
"""
        with tempfile.TemporaryDirectory() as temp:
            exe = Path(temp) / 'camera'
            subprocess.run(['g++', '-std=c++20', '-x', 'c++', '-', '-o', exe],
                           input=harness, text=True, check=True)
            subprocess.run([exe], check=True)
