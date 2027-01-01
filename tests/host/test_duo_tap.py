# SPDX-License-Identifier: GPL-3.0-or-later
"""Run the production Duo touch policy and swap retirement with a controlled GPU."""
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class DuoTapTest(unittest.TestCase):
    def run_cpp(self, source):
        with tempfile.TemporaryDirectory() as td:
            exe = Path(td) / 'check'
            subprocess.run(['c++', '-std=gnu++20', '-O2', '-pthread', '-I', ROOT,
                            '-x', 'c++', '-', '-o', exe], input=source, text=True, check=True)
            subprocess.run([exe], check=True)

    def test_unfold(self):
        self.run_cpp(r"""
#include "kernel/home_cores.h"
#include <cassert>
namespace idroid::shm { void futex_wake_all(std::atomic<uint32_t>*) {} }
using namespace idroid::home_cores;
int main() {
  static CdPage page{};
  std::atomic<uint32_t> deadline{};
  std::atomic<int> target{0};
  uint64_t seen = UINT64_MAX;
  assert(register_panel_worker(seen, 0, target));
  assert(!register_panel_worker(seen, 0, target));
  assert(!cd_unfold_limit(1, 0, 20, 12));
  cd_page = &page;
  page.trial = CD_BACKBOARD;
  page.kernel_hz = 120;
  until = &deadline;
  continuous_drag = true;
  constexpr uint64_t start = 2000000000ULL;
  on_panel_change(0, 2, start);
  on_panel_change(2, 3, start);
  assert(!deadline && !page.unfold_ns && !page.unfolds);
  unfold_boost(1);
  assert(remaining(deadline, now_ms()) > kSwipeMs && !page.unfold_ns);
  const auto early = page.opening_ns;
  assert(!early_inner_worker(0, early));
  assert(!early_inner_worker(1, early + 600000000ULL));
  assert(early_inner_worker(1, early + 1));
  assert(!early_inner_worker(1, early + 2));
  unfold_boost(4);
  assert(page.opening_ns);
  target = 1;
  on_panel_change(1, 2, start);
  on_panel_change(2, 3, start + 1000);
  assert(!page.opening_ns && page.unfold_boosts == 3 && page.unfolds == 1 && page.unfold_ns == start);
  assert(!page.taps[1].count && remaining(deadline, now_ms()) > kTapMs);
  assert(remaining(deadline, now_ms()) <= kUnfoldMs);
  page.inner = 1;
  page.inner_queued_ns = start + 20;
  assert(cd_inner_successor(start + 1, start + 50));
  assert(!cd_inner_successor(0, start + 50));
  assert(!cd_inner_successor(start + 20, start + 50));
  assert(!cd_inner_successor(start + 1, start + 19));
  assert(!cd_inner_successor(start + 1, start + 3000000000ULL));
  page.capped = 1;
  assert(!cd_inner_successor(start + 1, start + 50));
  page.capped = 0;
  page.inner = 0;
  assert(!cd_inner_successor(start + 1, start + 50));
  assert(!register_panel_worker(seen, 0, target));  // old worker may serve the new display
  assert(register_panel_worker(seen, 1, target));
  assert(!register_panel_worker(seen, 1, target));
  assert(!cd_unfold_limit(start - 1, 0, 15, 12));
  assert(cd_unfold_limit(start, 0, 15, 12));
  assert(!cd_unfold_limit(start, 1, 15, 12));
  assert(!cd_unfold_limit(start, 0, 11, 12));
  assert(!cd_unfold_limit(start, 0, 15, 20));  // larger low-RAM floor
  page.tight = 1;
  assert(!cd_unfold_limit(start, 0, 15, 12));
  page.tight = 0;
  assert(cd_unfold_limit(start + 15999999999ULL, 0, 20, 12));
  assert(!cd_unfold_limit(start + 16000000000ULL, 0, 20, 12));
  page.capped = 1;
  assert(!cd_unfold_limit(start + 1, 0, 20, 12));
  page.capped = 0;
  target = 0;
  on_panel_change(3, 1, start + 2);
  assert(!page.unfold_ns && !cd_unfold_limit(start + 3, 0, 20, 12));
  assert(!cd_cover_grace(start + 1));
  assert(cd_cover_grace(start + 2 + 711000000));
  const auto closed = start + 2;
  assert(!cd_cover_grace(closed + 1000000000));
  page.cover_off_ns = closed + 777000000;
  assert(cd_cover_grace(closed + 1084000000));
  assert(!cd_cover_grace(closed + 1277000000));
  page.cover_off_ns = closed + 1000000000;
  assert(!cd_cover_grace(closed + 1084000000));
  page.cover_off_ns = closed - 1;
  assert(!cd_cover_grace(closed + 1084000000));
  page.capped = 1;
  assert(!cd_cover_grace(start + 3));
  page.capped = 0;
  on_panel_change(1, 2, start + 4);
  assert(!cd_cover_grace(start + 5));
  on_panel_change(2, 1, start + 6);
  assert(!register_panel_worker(seen, 1, target));
  assert(register_panel_worker(seen, 0, target));
  end();
  for (int mode = 0; mode < 3; ++mode) {
    page.capped = mode == 0;
    page.kernel_hz = mode == 1 ? 60 : 120;
    page.trial = mode == 2 ? CD_AUTO : CD_BACKBOARD;
    unfold_boost(1);
    on_panel_change(1, 3, start);
    assert(!deadline && !page.unfold_ns && !cd_unfold_limit(start, 0, 20, 12));
    on_panel_change(3, 1, start + 1);
  }
}
""")

    def test_display_target_trials(self):
        src = (ROOT / 'kernel/iokit.cpp').read_text()
        a = src.index('    if (asked_ns && cd_no_target())')
        b = src.index('    if (cd_page) cd_trace("pace"', a)
        self.run_cpp(r"""
#include "kernel/duo_cadence.h"
#include "kernel/frame_pace.h"
#include <cassert>
#include <mutex>
struct FrameInfo { std::mutex lock; idroid::FramePace pace; } info;
bool g_split_deadlines = false;
FrameInfo& frame_info_for(int) { return info; }
bool stable_panel(int display) { return display == 1; }
int main() {
  static CdPage page{};
  cd_page = &page;
  page.kernel_hz = 120;
  page.inner = 1;
  auto run = [&](int trial) {
    page.trial = trial;
    struct { int display; unsigned id; uint64_t queued_ns; } swap{1, 8, 100000000};
    auto motion = &page.bucket[2 * CD_RATES + cd_rate(120)];
    const uint64_t asked_ns = 120000000, period_ns = 8333333, lead_ns = 10000000;
    uint64_t not_before_ns = 0;
    unsigned kept = 0;
    bool tap = false;
""" + src[a:b] + r"""
    return not_before_ns;
  };
  assert(run(CD_BACKBOARD) > 0);
  assert(run(CD_NO_TARGET) == 0 && page.targets_removed == 1);
  assert(run(CD_INNER_FAST) > 0 && page.inner_immediate == 1);
  page.capped = 1;
  assert(run(CD_NO_TARGET) > 0 && run(CD_INNER_FAST) > 0);
  assert(run(CD_COMBINED) > 0);
  page.capped = 0;
  assert(run(CD_COMBINED) == 0);
  assert(page.targets_removed == 2 && page.inner_immediate == 1);
}
""")

    def test_first_copy_budget(self):
        # Run the host's wait code with a deterministic clock and a scripted copy reply.
        src = (ROOT / 'gpu/host/gpu-host.cpp').read_text()
        a = src.index('    const bool rebuilding = first_after_resize_')
        b = src.index('    const uint64_t notified', a)
        self.run_cpp(r"""
#include "kernel/duo_cadence.h"
#include <cassert>
#include <chrono>
#include <utility>
enum class CopyState { kPending, kDrawn, kRefused };
struct Copy { CopyState state; };
struct Wait {
  int calls = 0;
  int answer;
  Copy& copy;
  std::chrono::steady_clock::time_point first;
  template<class F> bool wait_until(int&, std::chrono::steady_clock::time_point deadline, F ready) {
    if (++calls == 1) first = deadline;
    else if (cd_inner_fast(1))
      assert(calls <= 3 && deadline - first == std::chrono::milliseconds(calls == 2 ? 25 : 75));
    else assert(calls == 2 && deadline - first == std::chrono::milliseconds(50));
    if (answer == calls) copy.state = CopyState::kDrawn;
    return ready();
  }
};
static uint64_t record_now_ns() { return 6910487262400ULL; }
int main() {
  static CdPage page{};
  cd_page = &page;
  page.trial = CD_BACKBOARD;
  page.kernel_hz = 120;
  page.inner = 1;
  page.unfold_ns = 6910372485504ULL;
  auto run = [](int answer, bool resize, int budget, int render, int expected, bool drawn) {
    constexpr int kPresentDrawnMs = 50;
    int present_drawn_ms_ = budget, render_ms = render, hold = 0;
    bool first_after_resize_ = resize;
    uint32_t swap = 4782;
    uint64_t since_ns = 6910415686784ULL;
    std::pair<int, Copy> entry{};
    auto pending = &entry;
    Wait copy_changed_{0, answer, entry.second, {}};
""" + src[a:b] + r"""
    assert(!first_after_resize_ && drawn_ms == expected);
    assert((entry.second.state == CopyState::kDrawn) == drawn);
  };
  page.inner_queued_ns = 6910460791872ULL; // next inner swap queued within the first 50 ms
  run(0, true, 50, 0, 50, false);
  run(0, true, 50, 30, 80, false);
  run(1, true, 50, 0, 50, true);
  run(0, true, 120, 0, 120, false);
  page.capped = 1;
  run(2, true, 50, 0, 100, true);
  page.capped = 0;
  page.inner_queued_ns = 0;
  run(2, true, 50, 0, 100, true);
  run(0, true, 50, 0, 100, false);
  run(0, false, 50, 0, 50, false);
  page.trial = CD_INNER_FAST;
  run(3, true, 50, 0, 100, true);
  run(2, true, 50, 0, 50, true);
  run(0, true, 50, 0, 100, false);
  page.inner_queued_ns = 6910420791872ULL;
  run(0, true, 50, 0, 25, false);
  run(0, true, 50, 30, 55, false);
  run(1, true, 50, 0, 25, true);
  assert(page.inner_early_timeout == 2);
  run(0, true, 120, 0, 120, false);
  run(0, false, 50, 0, 50, false);
  page.capped = 1;
  run(2, true, 50, 0, 100, true);
  page.capped = 0;
  page.trial = CD_NO_TARGET;
  run(0, true, 50, 0, 50, false);
  page.trial = CD_COMBINED;
  run(0, true, 50, 0, 25, false);
  run(0, true, 120, 0, 120, false);
  assert(page.inner_early_timeout == 3);
  page.inner_queued_ns = 0;
  run(3, true, 50, 0, 100, true);
}
""")

    def test_tap(self):
        self.run_cpp(r"""
#include "kernel/home_cores.h"
#include <cassert>
namespace idroid::shm { void futex_wake_all(std::atomic<uint32_t>*) {} }
using namespace idroid::home_cores;
int main() {
  CdPage page{};
  cd_page = &page;
  page.trial = CD_BACKBOARD;
  page.kernel_hz = 120;
  std::atomic<uint32_t> deadline{};
  until = &deadline;
  continuous_drag = true;
  auto touch = [](int phase, uint64_t ns, float x=.5f) { on_touch_phase(phase, x, .5f, ns); };
  auto lift = [&] { touch(0, 100000000); touch(2, 206000000); };
  extend(kTapMs);
  const auto existing = deadline.load();
  touch(0, 1);
  assert(deadline.load() == existing);  // cover press during launch
  touch(3, 2);
  assert(!deadline);
  touch(0, 100000000);
  assert(remaining(deadline.load(), now_ms()) > kSwipeMs &&
         remaining(deadline.load(), now_ms()) <= kPressMs);
  touch(2, 206000000);
  assert(remaining(deadline.load(), now_ms()) > kSwipeMs &&
         remaining(deadline.load(), now_ms()) <= kTapMs);
  assert(!cd_tap_pace(0, 205999999, 206000000));
  assert(!cd_tap_pace(1, 206000000, 206000000));
  assert(cd_tap_pace(0, 206000000, 805999999));
  assert(!cd_tap_pace(0, 206000000, 806000000));
  cd_tap_begin(1, 209000000);
  cd_tap_begin(0, 205999999);
  cd_tap_begin(0, 444000000);
  cd_tap_begin(0, 450000000);
  auto& tap = page.taps[0];
  assert(tap.count == 1 && tap.samples == 1 && tap.total_ns == 238000000 && tap.over100 == 1);
  page.capped = 1;
  assert(!cd_tap_pace(0, 206000000, 207000000));
  lift();
  assert(remaining(deadline.load(), now_ms()) <= kLimitMs);
  page.capped = 0;
  page.trial = CD_AUTO;
  lift();
  assert(!cd_tap_pace(0, 206000000, 207000000));
  assert(remaining(deadline.load(), now_ms()) <= kLimitMs);
  page.trial = CD_BACKBOARD;
  page.kernel_hz = 60;
  lift();
  page.kernel_hz = 120;
  touch(0, 1); touch(2, 280000002); // long press past kTapDwellNs
  touch(0, 9); touch(2, 8); // bad timestamp
  touch(0, 1); touch(2, 100, .7f); // lift outside slop, no MOVE
  touch(0, 1); touch(1, 20, .8f); touch(2, 100); // return to origin
  assert(tap.count == 4 && !tap.pending);
  touch(0, 1000000); touch(2, 281000000); // exact 280 ms tap counts
  assert(tap.count == 5 && tap.pending == 281000000);
  page.inner = 1;
  end();
  touch(0, 100000000);
  assert(remaining(deadline, now_ms()) > kSwipeMs && remaining(deadline, now_ms()) <= kPressMs);
  extend(kTapMs);
  touch(0, 100000001);
  assert(remaining(deadline, now_ms()) > kPressMs);
  lift();
  assert(page.taps[1].pending && !tap.pending);
  touch(0, 300000000);
  assert(!page.taps[1].pending && !cd_tap_pace(1, 300000000, 300000000));
  touch(3, 320000000);
  assert(!deadline.load());
  lift();
  cd_tap_begin(1, 2000000000);
  assert(!page.taps[1].samples && !page.taps[1].pending);
}
""")

    def test_warm_resume_never_waits_for_host(self):
        src = (ROOT / 'kernel/gpu.cpp').read_text()
        connect = src[src.index('bool connect_host('):src.index('int dial()')]
        notify = src[src.index('bool notify_warm_resume()'):src.index('bool frame_thread(bool')]
        self.run_cpp(r"""
#include "kernel/gpu_link.h"
#include <sys/socket.h>
#include <sys/syscall.h>
#include <sys/un.h>
#include <unistd.h>
#include <cassert>
#include <cstddef>
#include <string>
using namespace idroid;
std::string g_host;
""" + connect + notify + r"""
int main() {
  alarm(4);
  assert(!notify_warm_resume());
  g_host = "@duo-resume-" + std::to_string(getpid());
  assert(!notify_warm_resume());
  int listener = socket(AF_UNIX, SOCK_SEQPACKET | SOCK_CLOEXEC, 0);
  sockaddr_un addr{};
  addr.sun_family = AF_UNIX;
  memcpy(addr.sun_path + 1, g_host.data() + 1, g_host.size() - 1);
  assert(!bind(listener, reinterpret_cast<sockaddr*>(&addr),
               offsetof(sockaddr_un, sun_path) + g_host.size()));
  assert(!listen(listener, 1));
  // No server accepts or replies while the app resumes.
  assert(notify_warm_resume());
  int peer = accept(listener, nullptr, nullptr);
  gpulink::Request rq{};
  assert(recv(peer, &rq, sizeof rq, 0) == sizeof rq);
  assert(rq.magic == gpulink::kMagic && rq.op == gpulink::kFrameThread && rq.scalars_in == 2);
  assert(rq.in[0] == static_cast<uint64_t>(getpid()) && rq.in[1] == gpulink::kWarmResume);
  assert(recv(peer, &rq, sizeof rq, 0) == 0);
  close(peer);
  // Fill the accept queue and ensure the next hint is dropped promptly.
  int count = 0;
  while (count < 16 && notify_warm_resume()) ++count;
  assert(count > 0 && count < 16);
  close(listener);
}
""")

    def test_dump_followup(self):
        self.run_cpp(r"""
#include "kernel/duo_dump.h"
#include <cassert>
#include <thread>
int main() {
  static CdPage page{};
  cd_page = &page;
  alarm(5);
  assert(cd_request_dump(cd_clock_ns(), 10));
  int hits = 0;
  // A request already pending when the worker starts must not be lost.
  cd_watch_dumps([&](unsigned gen, unsigned sample) {
    ++hits;
    if (hits == 1) {
      assert(gen == 1 && sample == 1);
      cd_write(&page.last[CD_GLASS], cd_read(&page.dump_ns) + 1);
      assert(cd_request_dump(cd_read(&page.dump_ns) + 61000000000ULL, 11));
    } else {
      assert(gen == 2 && sample == unsigned(hits - 1));
      if (hits == 3) _exit(0);
    }
  });
  return 1;
}
""")

    def test_retirement(self):
        src = (ROOT / 'kernel/iokit.cpp').read_text()
        types = src[src.index('struct SwapEvent {'):src.index('constexpr uint32_t kSwapWaitMs')]
        methods = src[src.index('bool stable_panel('):src.index('void* show_swaps(void*) {')]
        self.run_cpp(r"""
#include "kernel/duo_cadence.h"
#include <atomic>
#include <cassert>
#include <memory>
#include <mutex>
#include <vector>
""" + types + r"""
struct Composer {
  static bool composes(const Swap& s) { return s.layers.front().ycbcr; }
};
struct Panels {
  std::atomic<int> shown{0}, hinged{0}, returned[2]{};
  std::atomic<bool> on[2]{true, false};
} panels, *g_displays = &panels;
struct Front { std::mutex lock; unsigned id = 4; } g_front;
std::atomic<bool> g_front_on_host{true};
int reports, signals, fail;
namespace gpu {
bool event_wait(uint64_t name, uint64_t value, unsigned timeout) {
  assert(timeout == 0 && name == value && (name == 1 || name == 2));
  return name != unsigned(fail);
}
void event_signal(uint64_t name, uint64_t value) {
  assert(name == 3 && value == 9);
  ++signals;
}
}
void frame_info_tell(int display, unsigned id, int, int) {
  assert(!display && id == 8206); ++reports;
}
""" + methods + r"""
int main() {
  CdPage page{};
  page.trial = CD_BACKBOARD;
  page.kernel_hz = 120;
  cd_page = &page;
  Swap a;
  a.surface = 1; a.id = 8206; a.queued_ns = 100000000;
  a.presentable = true; a.waits = {{1,1}}; a.signals = {{3,9}};
  a.layers.push_back({1, {}, {}, std::make_shared<int>(1)});
  Swap b = a;
  b.surface = b.layers[0].surface = 2;
  b.queued_ns += 12000000; b.waits = {{2,2}};
  assert(!stale_candidate(a,b,149999999) && stale_candidate(a,b,150000000));
  page.trial = CD_INNER_FAST;
  page.inner = 1;
  assert(!stale_candidate(a,b,125000000));
  a.display = b.display = 1;
  assert(!stale_candidate(a,b,124999999) && stale_candidate(a,b,125000000));
  page.trial = CD_NO_TARGET;
  assert(!stale_candidate(a,b,125000000));
  page.trial = CD_COMBINED;
  assert(cd_no_target() && stale_candidate(a,b,125000000));
  assert(!stale_candidate(a,b,124999999));
  page.capped = 1;
  assert(!stale_candidate(a,b,125000000));
  page.capped = page.inner = 0;
  a.display = b.display = 0;
  page.trial = CD_BACKBOARD;
  auto reject = [&](Swap s) { assert(!stale_candidate(a,s,215000000)); };
  auto c = b; c.blank = true; reject(c);
  c = b; c.display = 1; reject(c);
  c = b; c.layers[0].held.reset(); reject(c);
  c = b; c.presentable = false; reject(c);
  c = b; c.layers[0].ycbcr = true; reject(c);
  c = b; c.signals.clear(); reject(c);
  c = b; c.waits.push_back({7,7}); reject(c);
  assert(!retire_stale(a,{}));
  auto retire = [&] { return retire_stale(a,b.waits[0]); };
  fail = 1; assert(!retire()); fail = 2; assert(!retire()); fail = 0;
  panels.hinged = 1; assert(!retire()); panels.hinged = 0;
  panels.on[0] = false; assert(!retire()); panels.on[0] = true;
  page.capped = 1; assert(!retire()); page.capped = 0;
  g_front.id = 1; assert(!retire()); g_front.id = 4;
  g_front_on_host = false; assert(!retire()); g_front_on_host = true;
  assert(!signals && !reports && !panels.returned[0]);
  assert(retire() && signals == 1 && reports == 1 && panels.returned[0] == 1);
  assert(g_front.id == 4 && page.stale_copies_skipped == 1);
}
""")
