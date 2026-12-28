# SPDX-License-Identifier: GPL-3.0-or-later
"""Compile and run the Duo hinge state machine and kernel hinge policy tests."""
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class DuoHingeTest(unittest.TestCase):
    def test_java_hinge_state(self):
        with tempfile.TemporaryDirectory() as temp:
            subprocess.run(
                [
                    "javac",
                    "--release",
                    "8",
                    "-encoding",
                    "UTF-8",
                    "-Xlint:all",
                    "-Xlint:-options",
                    "-d",
                    temp,
                    str(ROOT / "app/src/dev/foldora/o3/DuoHingeState.java"),
                    str(ROOT / "tests/android/DuoHingeStateTest.java"),
                ],
                check=True,
            )
            subprocess.run(
                ["java", "-ea", "-cp", temp, "dev.foldora.o3.DuoHingeStateTest"],
                check=True,
            )

    def test_kernel_hinge_policy(self):
        harness = r"""
#include "kernel/duo_hinge.h"
#include <cassert>
#include <cmath>
#include <limits>
using namespace idroid::duo;

int main() {
    // hinge_device_state: screen=1 always closed, >=175 open flat, else partial (>=30 or screen=2) or closed.
    assert(hinge_device_state(180.0, 1) == 1);
    assert(hinge_device_state(0.0, 1) == 1);
    assert(hinge_device_state(175.0, 2) == 3);
    assert(hinge_device_state(180.0, 2) == 3);
    assert(hinge_device_state(174.9, 2) == 2);
    assert(hinge_device_state(150.0, 2) == 2);
    assert(hinge_device_state(10.0, 2) == 2);
    assert(hinge_device_state(175.0, 0) == 3);
    assert(hinge_device_state(174.0, 0) == 2);
    assert(hinge_device_state(30.0, 0) == 2);
    assert(hinge_device_state(29.9, 0) == 1);

    const uint64_t t0 = 10'000'000'000ull;
    // Endpoints always report 0 velocity.
    assert(hinge_velocity(0.0, t0 + 20'000'000ull, 10.0, t0) == 0.0);
    assert(hinge_velocity(180.0, t0 + 20'000'000ull, 170.0, t0) == 0.0);
    // First sample / missing last_ns.
    assert(hinge_velocity(120.0, t0, 180.0, 0) == 0.0);
    // Settle resend (delta == 0).
    assert(hinge_velocity(120.0, t0 + 180'000'000ull, 120.0, t0) == 0.0);
    // Closing and opening rates.
    assert(std::fabs(hinge_velocity(160.0, t0 + 100'000'000ull, 170.0, t0) - (-100.0)) < 1e-9);
    assert(std::fabs(hinge_velocity(170.0, t0 + 100'000'000ull, 160.0, t0) - 100.0) < 1e-9);
    // Clamping at +/-500 deg/s.
    assert(hinge_velocity(100.0, t0 + 10'000'000ull, 170.0, t0) == -500.0);
    assert(hinge_velocity(170.0, t0 + 10'000'000ull, 100.0, t0) == 500.0);
    // Sub-ms and >500ms gaps and non-increasing timestamps yield 0.
    assert(hinge_velocity(160.0, t0 + 999'999ull, 170.0, t0) == 0.0);
    assert(hinge_velocity(160.0, t0 + 500'000'001ull, 170.0, t0) == 0.0);
    assert(hinge_velocity(160.0, t0, 170.0, t0) == 0.0);
    assert(hinge_velocity(160.0, t0 - 1'000'000ull, 170.0, t0) == 0.0);
    // NaN / Inf inputs yield 0.
    assert(hinge_velocity(std::numeric_limits<double>::quiet_NaN(), t0 + 20'000'000ull, 170.0, t0) == 0.0);
    assert(hinge_velocity(160.0, t0 + 20'000'000ull, std::numeric_limits<double>::infinity(), t0) == 0.0);

    // hinge_velocity_stale: missing updated_ns, clock skew, <200ms, >=200ms.
    assert(hinge_velocity_stale(t0, 0));
    assert(hinge_velocity_stale(t0 - 1, t0));
    assert(!hinge_velocity_stale(t0, t0));
    assert(!hinge_velocity_stale(t0 + 199'999'999ull, t0));
    assert(hinge_velocity_stale(t0 + 200'000'000ull, t0));
    return 0;
}
"""
        with tempfile.TemporaryDirectory() as temp:
            exe = Path(temp) / "duo_hinge"
            subprocess.run(
                [
                    "g++",
                    "-std=c++20",
                    "-Wall",
                    "-Wextra",
                    "-Werror",
                    "-I",
                    str(ROOT),
                    "-x",
                    "c++",
                    "-",
                    "-o",
                    str(exe),
                ],
                input=harness,
                text=True,
                check=True,
            )
            subprocess.run([str(exe)], check=True)
