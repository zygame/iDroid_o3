# SPDX-License-Identifier: GPL-3.0-or-later
"""Compile the same recovery policies as the panel and ikernel."""
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class DuoRecovery(unittest.TestCase):
    def test_cadence_and_interaction(self):
        source = ROOT / 'app/src/dev/foldora/o3/DuoRecovery.java'
        with tempfile.TemporaryDirectory() as temp:
            java = Path(temp) / 'Check.java'
            java.write_text("""
package dev.foldora.o3;
import static dev.foldora.o3.DuoRecovery.fasterCadence;
class Check {
    public static void main(String[] args) {
        assert fasterCadence(8333333, 8333334, 120, 60, 120) == 120;
        assert fasterCadence(11111110, 11111113, 120, 60, 120) == 90;
        assert fasterCadence(8333333, 8333334, 120, 120, 120) == 0;
        assert fasterCadence(8333333, 8333334, 90, 60, 120) == 0;
        assert fasterCadence(8333333, 8333334, 120, 60, 90) == 0;
        assert fasterCadence(8333333, 11111111, 120, 60, 120) == 0;
        assert fasterCadence(0, 8333334, 120, 60, 120) == 0;
        assert fasterCadence(16666666, 16666667, 120, 60, 120) == 0;
        assert DuoRecovery.checkDelay(120, 120) > DuoRecovery.checkDelay(120, 90);
        assert DuoRecovery.interactionDelay(120, 120, false) == 8000;
        assert DuoRecovery.interactionDelay(120, 60, false) == 3000;
        assert DuoRecovery.interactionDelay(120, 60, true) == 1500;
        assert DuoRecovery.windowMode(7, true, true, true, 120) == 0;
        assert DuoRecovery.windowMode(7, true, true, false, 120) == 7;
        assert DuoRecovery.windowMode(7, false, true, true, 120) == 7;
        assert DuoRecovery.windowMode(7, true, false, true, 120) == 7;
        assert DuoRecovery.windowMode(7, true, true, true, 60) == 7;
        assert DuoRecovery.stableFallback(120, 60, 120, 16631617, 16643691);
        assert !DuoRecovery.stableFallback(120, 60, 120, 8333333, 16643691);
        assert !DuoRecovery.stableFallback(120, 60, 90, 16631617, 16643691);
        assert !DuoRecovery.stableFallback(90, 60, 120, 16631617, 16643691);
        assert !DuoRecovery.stableFallback(120, 120, 120, 16631617, 16643691);
        for (int flags=0; flags<256; ++flags) {
            assert DuoRecovery.interactiveBoot((flags&1)!=0, (flags&2)!=0, (flags&4)!=0,
                    (flags&8)!=0, (flags&16)==0, (flags&32)!=0, (flags&64)==0 ? 1 : 2,
                    (flags&128)==0 ? 33 : 32) == (flags==0);
        }
        DuoRecovery.RateRetry retry = new DuoRecovery.RateRetry();
        assert !retry.allow(1, false, false, 120, 60, 120, 16631617, 16643691);
        assert !retry.allow(1, false, true, 120, 60, 120, 8333333, 16643691);
        assert retry.allow(1, false, true, 120, 60, 120, 16631617, 16643691);
        assert retry.allow(2, true, true, 120, 60, 120, 16631617, 16643691);
        assert !retry.allow(10000, false, true, 120, 60, 120, 16631617, 16643691);
        assert retry.allow(10001, false, true, 120, 60, 120, 16631617, 16643691);
        DuoRecovery r = new DuoRecovery();
        for (int i=0; i<20; i++) assert !r.retryPending(i*200, 9, 0);
        assert !r.retryPending(5000, 9, 42);
        assert !r.retryPending(7000, 10, 42);
        assert !r.retryPending(9000, 10, 43);
        assert !r.retryPending(14000, 10, 43);
        assert r.retryPending(16000, 10, 43);
        for (int i=17; i<35; ++i) assert !r.retryPending(i*1000, 10, 43);
        r.reset();
        for (int i=0; i<10; ++i) assert !r.diagnose(i*200, i);
        assert !r.diagnose(4000, 9);
        assert !r.diagnose(5000, 9);
        assert !r.diagnose(5999, 9);
        assert r.diagnose(6000, 9);
        assert !r.diagnose(6100, 9);
        assert !r.diagnose(6900, 9);
        assert !r.diagnose(7300, 10);
        assert !r.diagnose(8100, 10);
        r.reset();
        assert !r.diagnose(9400, 10);
        assert !r.diagnose(10300, 10);
        assert !r.diagnose(12500, 10);
        for (int i=0; i<10; ++i) assert !r.stalled(i*1000, i);
        assert !r.stalled(20000, 9);
        assert !r.stalled(21000, 9);
        assert !r.stalled(22000, 9);
        assert r.stalled(23000, 9);
        for (int i=24; i<38; ++i) assert !r.stalled(i*1000, 9);
        r.reset();
        for (int i=38; i<50; ++i) assert !r.stalled(i*1000, 0);
    }
}
""")
            subprocess.run(['javac', '-d', temp, source, java], check=True)
            subprocess.run(['java', '-ea', '-cp', temp, 'dev.foldora.o3.Check'], check=True)

    def test_warm_tap_hint(self):
        harness = r"""
#include "app/jni/duo_warm_tap.h"
#include <assert.h>
int main(void) {
    static struct CdPage page;
    cd_page = &page;
    page.trial = CD_COMBINED;
    page.kernel_hz = 120;
    page.inner = 1;
    uint64_t lift = 1000000000, now = lift + 200000000;
    cd_tap_lift(1, lift);
    struct CdHistory* h = &page.history[0];
    cd_record_row(h, lift - 1, "warmDone", 1, 0, 0, 0);
    cd_record_row(h, lift + 1, "warmDone", 1, 1, 0, 0);
    assert(!cd_warm_tap_pending(now, lift));
    cd_record_row(h, lift + 31000000, "warmDone", 1, 0, 0, 0);
    assert(cd_warm_tap_pending(now, lift) == lift + 31000000);
    assert(!cd_warm_tap_pending(lift + 100000000, lift));
    assert(!cd_warm_tap_pending(lift + 321000000, lift));
    assert(!cd_warm_tap_pending(now, lift + 1));
    page.capped = 1;
    assert(!cd_warm_tap_pending(now, lift));
    page.capped = 0;
    page.inner = 0;
    assert(!cd_warm_tap_pending(now, lift));
    page.inner = 1;
    page.dump_gen = 1;
    assert(!cd_warm_tap_pending(now, lift));
    cd_record_row(&page.history[1], now, "warmDone", 1, 0, 0, 0);
    assert(cd_warm_tap_pending(now, lift));
    cd_tap_begin(1, lift + 160000000);
    assert(!cd_warm_tap_pending(now, lift));
}
"""
        with tempfile.TemporaryDirectory() as temp:
            exe = Path(temp) / 'tap'
            subprocess.run(['cc', '-std=gnu11', '-I', ROOT, '-x', 'c', '-', '-o', exe],
                           input=harness, text=True, check=True)
            subprocess.run([exe], check=True)

    def test_camera_and_touch_wake(self):
        harness = """
#include "kernel/duo_recovery.h"
#include <cassert>
using namespace idroid::duo;
int main() {
    auto probe = [](unsigned sel, unsigned in, unsigned out, bool async=false,
                    bool io=false, bool packaged=false, unsigned type=42,
                    const char* model="iPhone19,4", const char* build="24B91034") {
        return camera_probe(model, build, "AppleCamera", "iDroidCamera", packaged,
                            type, sel, async, in, io, out);
    };
    assert(probe(3,1,0));
    assert(!probe(3,0,0) && !probe(3,1,1) && !probe(3,1,0,true));
    assert(!probe(3,1,0,false,true) && !probe(3,1,0,false,false,true));
    assert(!probe(3,1,0,false,false,false,41));
    assert(!probe(3,1,0,false,false,false,42,"iPhone14,7"));
    assert(!probe(3,1,0,false,false,false,42,"iPhone19,4","other"));
    for (unsigned sel : {34,35,89,102}) assert(!probe(sel,0,1));
    assert(!probe(4,0,0));
    TouchWake w;
    assert(!w.retry(1,5,0,0) && !w.retry(10,5,0,40));
    assert(!w.retry(1209,5,0,80) && w.retry(1210,5,0,80));
    assert(!w.retry(6000,5,0,120));
    assert(!w.retry(8000,5,80,120) && !w.retry(9000,5,120,120));
    assert(!w.retry(11000,5,120,160) && !w.retry(14000,6,120,160));
    assert(w.retry(16000,6,120,200) && !w.retry(20000,0,120,200));
}
"""
        with tempfile.TemporaryDirectory() as temp:
            exe = Path(temp) / 'duo'
            subprocess.run(['g++', '-std=c++20', '-I', ROOT, '-x', 'c++', '-', '-o', exe],
                           input=harness, text=True, check=True)
            subprocess.run([exe], check=True)
