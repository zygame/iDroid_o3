# SPDX-License-Identifier: GPL-3.0-or-later
"""Exercise boot preferences and the C panel / C++ host shared measurement layout."""
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class DuoCadenceTest(unittest.TestCase):
    def test_boot_and_sampling(self):
        with tempfile.TemporaryDirectory() as tmp:
            ctx = Path(tmp) / 'Context.java'
            ctx.write_text("""
package android.content;
public class Context {
    public static final int MODE_PRIVATE = 0;
    public Context getSharedPreferences(String p, int n) { return this; }
    public Context edit() { return this; }
    public Context putString(String k, String v) { return this; }
    public void apply() {}
}
""")
            test = Path(tmp) / 'Check.java'
            test.write_text("""
package dev.foldora.o3;
class R { static class string { static int duo_cadence_a, duo_cadence_b, duo_cadence_c, duo_cadence_d, duo_cadence_e, duo_cadence_f; } }
class DisplayLink {
    static boolean LOADED;
    static boolean beginCadence(String path, int n) { return false; }
}
class WatchSettings {
    static String pick;
    static String string(android.content.Context c, String k, String value) { return pick; }
}
class Check {
    public static void main(String[] args) {
        assert DuoCadence.F.ordinal() == 5;
        assert DuoCadence.E.ordinal() == 4;
        assert DuoCadence.D.ordinal() == 3;
        String gpu = PipelineSummary.read(new java.io.File(args[0]), 4096);
        assert gpu.equals("graphics_sig11=1 pipeline_not_made=1 colors={[91, 97]=1} format542_lines=1 widget_refusals=1");
        WatchSettings.pick = "unknown";
        assert DuoCadence.selected(null) == DuoCadence.A;
        for (DuoCadence trial : DuoCadence.values()) {
            WatchSettings.pick = trial.name();
            assert DuoCadence.selected(null) == trial;
            for (int rate : new int[]{30, 60, 90, 120}) {
                int want = rate == 120 && trial == DuoCadence.B ? 90 : rate;
                assert trial.bootHz(rate) == want;
            }
        }
        DuoCadence.sample(120, 90, 11110000, 11120000);
        DuoCadence.sample(120, 120, 8333333, 16666666);
        assert DuoCadence.summary().contains("=0/1/0/1 ");
        DuoCadence.prepare(null, null);
        assert DuoCadence.summary().contains("=0/0/0/0 ");
    }
}
""")
            subprocess.run(['javac', '-d', tmp, ctx, test,
                            ROOT / 'app/src/dev/foldora/o3/PipelineSummary.java',
                            ROOT / 'app/src/dev/foldora/o3/DuoCadence.java'], check=True)
            log = Path(tmp) / 'gpu-host.log'
            log.write_text('driver ended vkCreateGraphicsPipelines with signal 11: error\n'
                           'attachment format 542); refused (rt-refused-translation)\n'
                           'pipeline refused: client 100 WidgetRenderer_\n'
                           'metal2vulkan: pipeline not made: modules [address] colors [91, 97] depth 0\n')
            subprocess.run(['java', '-ea', '-cp', tmp, 'dev.foldora.o3.Check', log], check=True)

    def test_shared_page(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'stats'
            writer = Path(tmp) / 'panel'
            reader = Path(tmp) / 'host'
            subprocess.run(['cc', '-std=gnu11', '-I', ROOT, '-x', 'c', '-', '-o', writer],
                           input=r'''
#include "kernel/duo_cadence.h"
#include <assert.h>
int main(int argc, char** argv) {
  if (argc == 2) {
    struct CdPage initial = {.magic=CD_MAGIC, .trial=2};
    int fd = open(argv[1], O_CREAT|O_EXCL|O_WRONLY, 0600);
    assert(fd >= 0 && write(fd, &initial, sizeof initial) == sizeof initial);
    close(fd);
    cd_page = cd_map(argv[1]);
    assert(cd_page);
    cd_motion(10000000, 1, 90);
    cd_motion(42000000, 2, 90);
  } else {
    cd_page = cd_map(argv[1]);
    assert(cd_page);
    struct CdBucket* b = &cd_page->bucket[cd_rate(90)];
    assert(b->gap[CD_HOST].count == 1 && b->gap[CD_HOST].ns == 11000000);
    assert(b->delay[CD_DEFER].count == 1 && b->delay[CD_DEFER].ns == 3000000);
  }
}
''', text=True, check=True)
            subprocess.run(['c++', '-std=c++17', '-I', ROOT, '-x', 'c++', '-', '-o', reader],
                           input=r'''
#include "kernel/duo_cadence.h"
#include <cassert>
int main(int argc, char** argv) {
  cd_page = cd_map(argv[1]);
  if (argc > 2) { assert(!cd_page); return 0; }
  assert(cd_page && cd_page->trial == 2);
  cd_tick(CD_HOST, 12000000);
  cd_tick(CD_HOST, 23000000);
  cd_tick(CD_HOST, 23000000);
  cd_tick(CD_HOST, 45000000);
  cd_delay(CD_DEFER, 15000000, 18000000);
  cd_motion(50000000, 1, 120);
  auto drag = cd_at(50000000, 51000000);
  cd_write(&cd_page->kernel_hz, 120);
  assert(!cd_limit_drag(drag));
  cd_write(&cd_page->trial, CD_DRAG_LIMIT);
  assert(cd_limit_drag(drag));
  assert(!cd_limit_drag(cd_at(20000000, 25000000)));
  assert(!cd_limit_drag(cd_at(49000000, 51000000)));
  assert(!cd_limit_drag(cd_at(90000000, 90000000)));
  cd_write(&cd_page->capped, 1);
  assert(!cd_limit_drag(drag));
  cd_write(&cd_page->capped, 0);
  cd_motion(60000000, 2, 120);
  assert(!cd_limit_drag(cd_at(60000000, 61000000)));
  cd_write(&cd_page->inner, 1);
  cd_motion(70000000, 1, 120);
  auto inner = cd_at(70000000, 71000000);
  assert(inner != drag && cd_limit_drag(inner));
  cd_write(&cd_page->trial, CD_BACKBOARD);
  assert(!cd_limit_drag(inner));
  cd_tick(CD_BEGIN, 71000000);
  cd_tick(CD_BEGIN, 79000000);
  assert(inner->gap[CD_BEGIN].count == 1 && !drag->gap[CD_BEGIN].count);
  cd_write(&cd_page->trial, CD_DRAG_LIMIT);
  cd_tick(CD_GLASS, 80000000);
  cd_motion(300000000, 1, 120);
  cd_motion(1060000000, 1, 120);
  cd_tick(CD_GLASS, 1100000000);
  assert(inner->stalls[0] == 1 && inner->stalls[3] == 1);
  assert(inner->overlap == 110000000 && inner->longest == 1020000000);
  cd_tick(CD_GLASS, 3100000000);
  assert(inner->stalls[0] == 1); // idle gap
  cd_motion(4000000000, 1, 120);
  cd_motion(4210000000, 1, 120);
  cd_tick(CD_GLASS, 4250000000);
  assert(inner->stalls[0] == 2 && inner->stalls[1] == 1);
  cd_write(&cd_page->kernel_hz, 90);
  assert(!cd_limit_drag(drag));
}
''', text=True, check=True)
            subprocess.run([writer, path], check=True)
            subprocess.run([reader, path], check=True)
            subprocess.run([writer, path, 'verify'], check=True)
            path.write_bytes(b'bad')
            subprocess.run([reader, path, 'reject'], check=True)
