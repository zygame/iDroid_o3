# SPDX-License-Identifier: GPL-3.0-or-later
"""Exercise boot preferences and the C panel / C++ host shared measurement layout."""
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class DuoCadenceTest(unittest.TestCase):
    def test_duo_fixed_heartbeat(self):
        src = (ROOT / 'kernel/proc.cpp').read_text()
        policy = src[src.index('static bool duo_disable_apt('):src.index('// Replaces this process\'s guest image')]
        a = src.index('  const bool disable_apt = duo_disable_apt(')
        copy = src[a:src.index('  diskimage::ExecRequest request;', a)]
        a = src.index('    // Record the first heartbeat')
        stats = src[a:src.index('    static std::atomic<pid_t> watcher', a)]
        with tempfile.TemporaryDirectory() as tmp:
            check = Path(tmp) / 'apt.cpp'
            check.write_text(r"""
#include "kernel/duo_cadence.h"
#include <cassert>
#include <string_view>
#include <vector>
namespace identity {
struct Model { const char* machine; } model;
const Model& get() { return model; }
}
""" + policy + r"""
static CdPage page{};
void run(const char* machine, const char* g_panel_env, std::vector<const char*> input,
         unsigned expected, bool enabled, int beat) {
  cd_page = &page;
  identity::model.machine = machine;
  const auto envp_in = input.data();
  int nenv = input.size();
  int argc = 0;
  const char** argv_in = nullptr;
  char** argv = nullptr;
""" + copy + r"""
  assert(envp[nenv] == nullptr);
  assert(nenv == int(input.size()) + disable_apt);
  for (size_t i = 0; i < input.size(); ++i) assert(!strcmp(envp[i], input[i]));
  for (bool backboard : {false, true}) {
""" + stats + r"""
    assert(page.apt_entries[backboard] == expected);
    assert(page.apt_env_one[backboard] == enabled);
    assert(page.heartbeat[backboard] == beat);
  }
  for (int i = 0; i < nenv; ++i) free(envp[i]);
  free(envp);
}
int main() {
  const char *duo = "iPhone19,4", *hz = "CA_HEARTBEAT_RATE=120";
  run(duo, hz, {"PATH=/bin", hz}, 1, true, 120);
  run(duo, hz, {hz, "CA_DISABLE_APT_EXTRA=0"}, 1, true, 120);
  run(duo, hz, {"CA_DISABLE_APT=0", hz}, 1, false, 120);
  run(duo, hz, {hz, "CA_DISABLE_APT=1"}, 1, true, 120);
  run(duo, hz, {"CA_HEARTBEAT_RATE=240", hz}, 0, false, 240);
  run(duo, hz, {}, 0, false, 0);
  run(duo, nullptr, {hz}, 0, false, 120);
  run("iPhone14,7", hz, {hz}, 0, false, 120);
  run("iPad16,3", hz, {hz}, 0, false, 120);
  for (int rate : {30, 60, 90, 120}) {
    char key[48];
    snprintf(key, sizeof key, "CA_HEARTBEAT_RATE=%d", rate);
    std::vector<const char*> full(20, "OTHER=1");
    full.push_back(key);
    run(duo, key, full, 1, true, rate);
  }
}
""")
            exe = Path(tmp) / 'apt'
            subprocess.run(['c++', '-std=gnu++20', '-I', ROOT, str(check), '-o', exe], check=True)
            subprocess.run([exe], check=True)

    def test_overlay_rates(self):
        with tempfile.TemporaryDirectory() as tmp:
            check = Path(tmp) / "Check.java"
            check.write_text("""
package dev.foldora.o3;
public class Check {
    public static void main(String[] args) {
        long[] a = {1, 2, 3, 1, 8, 7, 0}, b = {1, 2, 3, 1, 188, 97, 0};
        long t = 1500000000L;
        assert CadenceRates.line(a, b, t, true).equals("Begin 120 | Glass 60 fps");
        assert CadenceRates.line(a, a, t, false).equals("Begin 0 | Glass 0 fps");
        assert CadenceRates.line(a, a, t, true).contains("Glass --");
        for (int i = 0; i < 4; i++) {
            b[i]++;
            assert CadenceRates.line(a, b, t, true) == null;
            b[i]--;
        }
        b[6]++;
        assert CadenceRates.line(a, b, t, true).contains("Glass --");
        assert CadenceRates.line(b, a, t, true) == null;
        assert CadenceRates.line(null, b, t, true) == null;
    }
}
""")
            subprocess.run(["javac", "-d", tmp, str(check),
                            str(ROOT / "app/src/dev/foldora/o3/CadenceRates.java")], check=True)
            subprocess.run(["java", "-ea", "-cp", tmp, "dev.foldora.o3.Check"], check=True)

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
class R { static class string { static int duo_cadence_a, duo_cadence_e, duo_cadence_g, duo_cadence_h, duo_cadence_i; } }
class DisplayLink {
    static boolean LOADED;
    static int nativeId;
    static boolean beginCadence(String path, int n) { nativeId = n; return path != null; }
}
class WatchSettings {
    static String pick;
    static String string(android.content.Context c, String k, String value) { return pick; }
}
class Check {
    public static void main(String[] args) {
        assert DuoCadence.values().length == 5;
        DisplayLink.LOADED = true;
        java.io.File home = new java.io.File(args[0]).getParentFile();
        for (String old : new String[]{"A", "B", "C", "D", "E", "F", "unknown", null}) {
            WatchSettings.pick = old;
            boolean touch = "E".equals(old) || "F".equals(old);
            DuoCadence choice = DuoCadence.selected(null);
            assert choice == (touch ? DuoCadence.E : DuoCadence.A);
            assert DuoCadence.prepare(home, choice) != null;
            assert DisplayLink.nativeId == (touch ? 4 : 0);
            assert DuoCadence.interactive() == touch;
            WatchSettings.pick = "A";
            assert DuoCadence.interactive() == touch;
        }
        for (DuoCadence t : new DuoCadence[]{DuoCadence.G, DuoCadence.H, DuoCadence.I}) {
            WatchSettings.pick = t.name();
            assert DuoCadence.selected(null) == t;
            assert DuoCadence.prepare(home, t) != null && DuoCadence.interactive();
            assert DisplayLink.nativeId == t.name().charAt(0) - 'A';
        }
        String gpu = PipelineSummary.read(new java.io.File(args[0]), 4096);
        assert gpu.equals("graphics_sig11=1 pipeline_not_made=1 colors={[91, 97]=1} format542_lines=1 widget_refusals=1");
        DuoCadence.sample(120, 90, 11110000, 11120000);
        DuoCadence.sample(120, 120, 8333333, 16666666);
        assert DuoCadence.summary().contains("=0/1/0/1 ");
        DuoCadence.noteRenewal();
        assert DuoCadence.summary().contains("layer_renewals=1");
        assert DuoCadence.prepare(home, null) == null && DisplayLink.nativeId == 0;
        assert DuoCadence.summary().contains("=0/0/0/0 ");
        assert !DuoCadence.interactive() && DuoCadence.summary().contains("layer_renewals=0");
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
    for (int trial = -1; trial <= 9; ++trial)
      assert(cd_valid_trial(trial) == (trial == 0 || trial == 4 || trial == 6 || trial == 7 || trial == 8));
    struct CdPage initial = {.magic=CD_MAGIC, .trial=CD_BACKBOARD};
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
#include "kernel/display_link.h"
#include <cassert>
int main(int argc, char** argv) {
  cd_page = cd_map(argv[1]);
  if (argc > 2) { assert(!cd_page); return 0; }
  assert(cd_page && cd_page->trial == CD_BACKBOARD);
  cd_tick(CD_HOST, 12000000);
  cd_tick(CD_HOST, 23000000);
  cd_tick(CD_HOST, 23000000);
  cd_tick(CD_HOST, 45000000);
  cd_delay(CD_DEFER, 15000000, 18000000);
  cd_motion(50000000, 1, 120);
  auto drag = cd_at(50000000, 51000000);
  assert(drag == &cd_page->bucket[cd_rate(120)]);
  assert(!cd_at(49000000, 51000000) && !cd_at(90000000, 90000000));
  cd_motion(60000000, 2, 120);
  assert(cd_at(60000000, 61000000) == &cd_page->bucket[CD_RATES + cd_rate(120)]);
  cd_write(&cd_page->inner, 1);
  cd_motion(70000000, 1, 120);
  auto inner = cd_at(70000000, 71000000);
  assert(inner == &cd_page->bucket[2 * CD_RATES + cd_rate(120)]);
  cd_write(&cd_page->kernel_hz, 120);
  assert(cd_short_pace(inner, 1) && cd_short_pace(drag, 0));
  assert(!cd_no_target() && !cd_inner_fast(1));
  for (unsigned trial = 6; trial <= 8; ++trial) {
    cd_write(&cd_page->trial, trial);
    assert(cd_short_pace(inner, 1) && !cd_inner_fast(0));
    assert(cd_no_target() == (trial == 6 || trial == 8));
    assert(cd_inner_fast(1) == (trial == 7 || trial == 8));
    cd_write(&cd_page->inner, 0);
    assert(!cd_inner_fast(1) && cd_no_target() == (trial == 6 || trial == 8));
    cd_write(&cd_page->inner, 1);
    cd_write(&cd_page->capped, 1);
    assert(!cd_no_target() && !cd_inner_fast(1));
    cd_write(&cd_page->capped, 0);
    cd_write(&cd_page->kernel_hz, 60);
    assert(!cd_no_target() && !cd_inner_fast(1));
    cd_write(&cd_page->kernel_hz, 120);
  }
  cd_write(&cd_page->trial, CD_BACKBOARD);
  assert(!cd_short_pace(nullptr, 1) && !cd_short_pace(drag, 1));
  assert(cd_short_pace(cd_at(60000000, 61000000), 0));
  assert(!cd_short_pace(&cd_page->bucket[cd_rate(60)], 0));
  assert(!cd_short_pace(&cd_page->bucket[cd_rate(90)], 0));
  cd_write(&cd_page->capped, 1);
  assert(!cd_short_pace(inner, 1));
  cd_write(&cd_page->capped, 0);
  cd_write(&cd_page->trial, CD_AUTO);
  assert(!cd_short_pace(inner, 1));
  cd_write(&cd_page->trial, CD_BACKBOARD);
  assert(!cd_tight(100,12,0) && cd_tight(100,11,0));
  assert(cd_tight(100,15,1) && !cd_tight(100,16,1));
  assert(!cd_tight(0,0,1) && !cd_tight(100,-1,1));
  uint32_t kind = 0, ms = 0;
  struct DisplayPacket bp = display_make_boost_packet(kDisplayBoostTap, 450);
  assert(display_parse_boost_packet(&bp, &kind, &ms) && kind == kDisplayBoostTap && ms == 450);
  bp = display_make_boost_packet(kDisplayBoostPress, 0);
  assert(display_parse_boost_packet(&bp, &kind, &ms) && kind == kDisplayBoostPress && ms == kDisplayBoostMinMs);
  bp = display_make_boost_packet(kDisplayBoostTap, 2000);
  assert(display_parse_boost_packet(&bp, &kind, &ms) && kind == kDisplayBoostTap && ms == kDisplayBoostMaxMs);
  bp = display_make_boost_packet(99, 160);
  assert(!display_parse_boost_packet(&bp, &kind, &ms));
  bp = (struct DisplayPacket){kDisplayRefresh, kDisplayBoostTap, 160, 0, 0};
  assert(!display_parse_boost_packet(&bp, &kind, &ms));
  assert(!cd_request_dump(100, 0));
  cd_trace("old", 1, 2, 3, 4);
  for (int n=0; n<CD_ROWS; ++n) cd_trace("begin", 1, n, 0, 0);
  assert(cd_request_dump(100, 284));
  assert(!cd_request_dump(101, 285));
  assert(!cd_request_dump(70000000000ULL, 284));
  cd_trace("copyDone", 3, 4, 1, 12345);
  static char csv[CD_ROWS * 192 + 128];
  cd_format(&cd_page->history[0], csv, sizeof csv);
  assert(!strstr(csv, ",old,") && strstr(csv, ",stall,284,") && !strstr(csv, ",copyDone,"));
  cd_format(&cd_page->history[1], csv, sizeof csv);
  assert(strstr(csv, ",copyDone,3,4,1,12345"));
  assert(cd_request_dump(70000000000ULL, 285));
  assert(cd_page->dump_gen == 2);
  cd_panel("panel", 1, 2, 3, 4);
  cd_page->unfold_ns = cd_clock_ns();
  cd_trace("glass", 5, 6, 7, 8);
  cd_page->unfold_ns = 0;
  for (int n=0; n<CD_ROWS; ++n) cd_trace("begin", 1, n, 0, 0);
  cd_format(&cd_page->history[2], csv, sizeof csv);
  assert(strstr(csv, ",panel,1,2,3,4") && strstr(csv, ",glass,5,6,7,8") && !strstr(csv, ",begin,"));
  assert(cd_glass_time(10, 20, 1, 1) == 0);
  assert(cd_glass_time(10, 20, 2, 1) == 10);
  assert(cd_glass_time(20, 20, 1, 1) == 20);
  assert(cd_glass_time(21, 20, 1, 1) == 21);
  CdPairs slow;
  slow.begin(51, 1000000000, 123);
  assert(slow.finish(51, 1200000000, 1190000000) == 200000000);
  cd_format(&cd_page->history[2], csv, sizeof csv);
  assert(strstr(csv, ",swapPart,51,123,190000000,10000000"));
  CdPairs pairs;
  pairs.begin(1,71000000);
  pairs.begin(33,72000000);
  assert(pairs.finish(1,73000000) == 0);
  assert(pairs.finish(33,74000000) == 2000000);
  pairs.finish(33,75000000);
  pairs.begin(2,76000000);
  pairs.finish(2,112000000);
  assert(inner->delay[CD_PAIR_WALL].count==1 && inner->delay[CD_PAIR_WALL].ns==2000000);
  assert(inner->delay[CD_PAIR_GAP].count==1 && inner->delay[CD_PAIR_GAP].ns==2000000);
  CdSwapTrace trace;
  trace.begin(1, 71000000, 9000);
  trace.finish(1, 73000000, 19000);
  trace.begin(2, 78000000, 20000);
  trace.finish(3, 79000000, 24000);
  trace.begin(4, 90000000, 25000);
  trace.finish(4, 112000000, 30000);
  assert(inner->delay[CD_SWAP_WALL].count == 1 && inner->delay[CD_SWAP_WALL].ns == 2000000);
  assert(inner->delay[CD_SWAP_CPU].ns == 10000);
  assert(inner->delay[CD_INTER_SWAP].count == 1 && inner->delay[CD_INTER_SWAP].ns == 5000000);
  cd_target(0, 1000000, true);
  cd_target(0, 9333333, true);
  cd_target(1, 1000000, true);
  cd_target(1, 17666667, true);
  cd_target(1, 26000000, false);
  cd_target(1, 34333333, true);
  cd_target(1, 134333333, true);
  assert(cd_page->target_gaps[0][0] == 1 && !cd_page->target_gaps[0][1]);
  assert(cd_page->target_gaps[1][1] == 1 && !cd_page->target_gaps[1][0] && !cd_page->target_gaps[1][3]);
  cd_tick(CD_BEGIN, 71000000);
  cd_tick(CD_BEGIN, 79000000);
  assert(inner->gap[CD_BEGIN].count == 1 && !drag->gap[CD_BEGIN].count);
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
  cd_write(&cd_page->trial, 5);
  assert(!cd_map(argv[1]));
  cd_write(&cd_page->trial, CD_BACKBOARD);
}
''', text=True, check=True)
            subprocess.run([writer, path], check=True)
            subprocess.run([reader, path], check=True)
            subprocess.run([writer, path, 'verify'], check=True)
            path.write_bytes(b'bad')
            subprocess.run([reader, path, 'reject'], check=True)
