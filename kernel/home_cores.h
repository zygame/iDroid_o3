// SPDX-License-Identifier: GPL-3.0-or-later

// --home-cores: an opt-in experiment for the work SpringBoard does before the
// compositor has a frame to report. Only the deadline crosses process boundaries.
#pragma once

#include <sched.h>
#include <unistd.h>

#include <atomic>
#include <cerrno>
#include <chrono>
#include <mutex>

#include "cpu_topo.h"
#include "duo_cadence.h"
#include "shm.h"

namespace idroid::home_cores {

inline std::atomic<uint32_t>* until;  // in the shared arena, null unless requested
constexpr uint32_t kLimitMs = 80;
constexpr uint32_t kPressMs = CD_PRESS_MS;
constexpr uint32_t kSwipeMs = 240;
constexpr uint32_t kTapMs = CD_TAP_MS;
constexpr uint32_t kUnfoldMs = 900;
constexpr uint32_t kMaxWindowMs = kUnfoldMs;
constexpr uint64_t kTapDwellNs = kPressMs * 1000000ULL;

// Only the primary Duo contact uses this, on the same path as g_fingers.
// Coordinates are normalized. Ignore tap jitter and a lift after a pause.
struct Swipe {
  float start_x, start_y;
  uint64_t moved, down;
  bool tap;

  bool within_slop(float x, float y) const {
    const float dx = x - start_x, dy = y - start_y;
    return dx * dx + dy * dy < 0.02f * 0.02f;
  }

  uint32_t window(uint32_t phase, float x, float y, uint64_t ns) {
    tap = false;
    if (phase == 0) {
      down = ns;
      start_x = x;
      start_y = y;
      moved = 0;
    } else if (phase == 1) {
      if (!within_slop(x, y)) moved = ns;
    } else {
      tap = phase == 2 && down && ns >= down && ns - down <= kTapDwellNs &&
            !moved && within_slop(x, y);
      down = 0;
      const bool fresh = moved && ns >= moved && ns - moved <= 40000000;
      moved = 0;
      if (phase == 2 && fresh) return kSwipeMs;
    }
    return kLimitMs;
  }
};
inline bool continuous_drag = false;  // Duo only, set before launchd forks

inline uint32_t now_ms() {
  using namespace std::chrono;
  return duration_cast<milliseconds>(steady_clock::now().time_since_epoch()).count();
}

inline uint32_t remaining(uint32_t end, uint32_t now) {
  const uint32_t left = end - now;  // monotonic milliseconds wrap
  return end && left <= kMaxWindowMs ? left : 0;
}

inline bool renew_drag(uint32_t phase, uint32_t left) {
  return phase == 1 && left <= kLimitMs / 2;
}

inline void begin(uint32_t duration) {
  if (!until) return;
  // An active Duo watcher will recheck the deadline at its original expiry.
  const uint32_t now = now_ms();
  const auto old = until->exchange(now + duration);
  if (!continuous_drag || !remaining(old, now)) shm::futex_wake_all(until);
}

inline void extend(uint32_t duration) {
  if (!until || !duration) return;
  const uint32_t now = now_ms();
  uint32_t cur = until->load(std::memory_order_acquire);
  for (;;) {
    const uint32_t left = remaining(cur, now);
    if (left >= duration) return;
    if (until->compare_exchange_weak(cur, now + duration, std::memory_order_acq_rel,
                                     std::memory_order_acquire)) {
      if (!continuous_drag || !left) shm::futex_wake_all(until);
      return;
    }
  }
}

// No synthetic touch. A rising angle can start the inner scene while Android
// still reports the cover display. Renew on handoff and once it starts showing.
inline void unfold_boost(unsigned stage) {
  if (!until || !continuous_drag || !cd_interactive()) return;
  // A confirmed open can take over 600 ms just to request the inner mode.
  const auto duration = stage == 2 ? kUnfoldMs : kTapMs;
  extend(duration);
  if (stage == 1 || stage == 4) cd_write(&cd_page->opening_ns, cd_clock_ns());
  cd_add(&cd_page->unfold_boosts, 1);
  cd_panel("foldCpu", stage, duration, cd_read(&cd_page->panel_epoch), 0);
}

inline void on_panel_change(uint8_t previous, uint8_t next, uint64_t now) {
  if (!cd_page || !previous || (previous == 1) == (next == 1)) return;
  cd_write(&cd_page->opening_ns, 0);
  cd_write(&cd_page->closed_ns, next == 1 && cd_interactive() ? now : 0);
  const bool opening = previous == 1;
  cd_write(&cd_page->unfold_ns, opening && cd_interactive() ? now : 0);
  if (opening) cd_add(&cd_page->unfolds, 1);
  if (cd_backboard_trial(cd_read(&cd_page->trial))) cd_add(&cd_page->panel_epoch, 1);
  cd_panel("panel", previous, next, cd_read(&cd_page->panel_epoch), now);
  if (opening) unfold_boost(2);
}

inline void end() {
  if (until && until->load() && until->exchange(0)) shm::futex_wake_all(until);
}

inline constexpr bool touch_starts(uint32_t phase) { return phase == 0 || phase == 2; }
inline constexpr bool touch_cancels(uint32_t phase) { return phase == 3; }

// Finger down (0) starts the bounded P-core window for SpringBoard's touch handling, and
// finger lift (2) refreshes it so tap recognition, App launch, and fling start stay on P-cores
// until SwapBegin. Duo keeps the timed window across swaps during scrolling.
// Cancel (3) ends the window immediately.
inline void on_touch_phase(uint32_t phase, float x, float y, uint64_t ns) {
  if (!until) return;
  static Swipe primary{};
  if (continuous_drag && (phase == 0 || touch_cancels(phase))) cd_clear_tap();
  auto duration = continuous_drag ? primary.window(phase, x, y, ns) : kLimitMs;
  const bool interactive = continuous_drag && cd_interactive();
  if (interactive && phase == 0) duration = kPressMs;
  // A short tap can launch a scene well after the ordinary 80 ms placement ends.
  // Share the bounded window without counting the tap as a fling.
  if (continuous_drag && primary.tap && cd_page) {
    // Measure A as well so a control boot can be compared with E.
    if (interactive) duration = kTapMs;
    cd_tap_lift(cd_read(&cd_page->inner) != 0, ns);
  }
  // Cover the whole tap dwell and keep an existing launch/unfold boost.
  if (interactive && touch_starts(phase)) extend(duration);
  else if (touch_starts(phase)) begin(duration);
  else if (touch_cancels(phase)) end();
  else if (continuous_drag && renew_drag(phase, remaining(until->load(), now_ms()))) begin(kLimitMs);
}

inline bool choose(const cpu_topo::Info& info, const cpu_set_t& allowed, cpu_set_t* fast) {
  if (!info.heterogeneous) return false;
  CPU_AND(fast, &allowed, &info.p_mask);
  return CPU_COUNT(fast) >= 2 && !CPU_EQUAL(fast, &allowed);
}

// The compositor can begin a frame on one worker and finish it on another.
// Keep their affinity masks independent, including across a panel change.
enum class SwapStage { Begin, End };
struct Placement {
  std::mutex lock;
  const pid_t main = getpid();
  cpu_set_t saved{}, fast{};
  bool enabled = true, placed = false, backboard = false;
  struct Worker {
    std::atomic<pid_t> tid{0};
    cpu_set_t saved{}, fast{};
    bool placed = false;

    void restore() { restore_tid(tid.load(), saved, fast, placed); }
  };
  Worker begin, end;

  static bool place_tid(pid_t tid, cpu_set_t& s, cpu_set_t& f, bool& p) {
    if (p || tid <= 0) return false;
    if (sched_getaffinity(tid, sizeof s, &s) != 0 || !choose(cpu_topo::info(), s, &f)) return false;
    p = sched_setaffinity(tid, sizeof f, &f) == 0;
    return p;
  }

  static bool restore_tid(pid_t tid, cpu_set_t& s, cpu_set_t& f, bool& p) {
    if (!p || tid <= 0) return false;
    cpu_set_t current{};
    // Leave an intervening change of cpuset or affinity alone.
    const int rc = sched_getaffinity(tid, sizeof current, &current);
    if (rc != 0 && errno == ESRCH) {
      p = false;
      return false;
    }
    const bool ours = rc == 0 && CPU_EQUAL(&current, &f);
    if ((rc != 0 || ours) && sched_setaffinity(tid, sizeof s, &s) != 0) {
      if (errno == ESRCH) {
        p = false;
        return false;
      }
      // Do not overwrite the original mask on the next touch.
      logf("home-cores: cannot restore affinity (errno %d)", errno);
      return false;
    }
    p = false;
    return ours;
  }

  void place_workers() {  // lock held
    auto place = [](Worker& w) {
      if (place_tid(w.tid.load(), w.saved, w.fast, w.placed) && cd_page)
        cd_add(&cd_page->compositor_placements, 1);
    };
    // A single-thread compositor must only save its original mask once.
    if (begin.tid.load() == end.tid.load()) {
      if (!begin.placed) place(end);
      return;
    }
    place(end);
    if (cd_interactive() || !end.tid.load()) place(begin);
  }

  void restore() {
    restore_tid(main, saved, fast, placed);
    begin.restore();
    end.restore();
  }
};

// Process lifetime, like the watcher. An exec in the same Linux process can
// leave host threads running, so disable the old placement on an image change.
inline std::atomic<Placement*> owner;
inline bool needs_watcher(bool selected) {
  auto* p = owner.load();
  if (!p || p->main != getpid()) return selected && gettid() == getpid();
  std::lock_guard guard(p->lock);
  p->enabled = selected;
  if (!selected) {
    p->restore();
    p->begin.tid.store(0);
    p->end.tid.store(0);
  }
  return false;
}

// The first inner SwapBegin may precede the host switch. Do not change
// the visible panel or route input until the host actually switches.
inline bool early_inner_worker(int display, uint64_t now) {
  if (display != 1 || !cd_interactive()) return false;
  uint64_t start = cd_read(&cd_page->opening_ns);
  if (!start || now < start || now - start >= kTapMs * 1000000ULL) return false;
  return __atomic_compare_exchange_n(&cd_page->opening_ns, &start, 0, false,
                                     __ATOMIC_ACQ_REL, __ATOMIC_ACQUIRE);
}

// A worker can serve both panels. After a switch let the target panel's
// workers register again, without taking the placement lock on every swap.
inline bool register_panel_worker(uint64_t& seen, int display, const std::atomic<int>& hinged) {
  const uint64_t epoch = cd_page ? cd_read(&cd_page->panel_epoch) : 0;
  if (seen == epoch) return false;
  const int target = hinged.load(std::memory_order_acquire);
  if (target >= 0 && display != target && cd_interactive()) return false;
  seen = epoch;
  return true;
}

inline void register_compositor_thread(SwapStage stage) {
  auto* p = owner.load(std::memory_order_acquire);
  if (!p || !p->backboard || p->main != getpid()) return;
  auto& worker = stage == SwapStage::Begin ? p->begin : p->end;
  const pid_t me = gettid();
  if (me == p->main || worker.tid.load() == me) return;
  std::lock_guard guard(p->lock);
  if (!p->enabled || worker.tid.load() == me) return;
  worker.restore();
  if (worker.placed) return;  // retry a failed restore before reusing its saved mask
  worker.tid.store(me);
  if (until && remaining(until->load(), now_ms()) && (!cd_page || !cd_read(&cd_page->capped)))
    p->place_workers();
}

// A child inherits its creator's affinity. End the placement before cloning
// a thread or process and keep the watcher out until creation has finished.
struct ClonePlacement {
  Placement* owner;
  std::unique_lock<std::mutex> lock;
  bool* resume = nullptr;
  cpu_set_t *saved = nullptr, *fast = nullptr;

  bool owns_lock() const { return lock.owns_lock(); }

  void suspend(pid_t tid, cpu_set_t& s, cpu_set_t& f, bool& placed) {
    if (Placement::restore_tid(tid, s, f, placed) && continuous_drag && cd_interactive()) {
      resume = &placed;
      saved = &s;
      fast = &f;
    }
  }

  explicit ClonePlacement(Placement* p) : owner(p) {
    if (!p) return;
    const pid_t me = gettid();
    if (me != p->main && me != p->begin.tid.load() && me != p->end.tid.load()) return;
    lock = std::unique_lock(p->lock);
    if (me == p->main) suspend(me, p->saved, p->fast, p->placed);
    for (auto* w : {&p->begin, &p->end})
      if (me == w->tid.load()) suspend(me, w->saved, w->fast, w->placed);
  }

  ~ClonePlacement() {
    // The watcher may sleep until expiry. Resume only the creator in the
    // parent, without changing the child's mask or renewing the deadline.
    if (!resume || getpid() != owner->main || !owner->enabled || !until ||
        !cd_interactive() || !remaining(until->load(), now_ms())) return;
    cpu_set_t current{};
    if (sched_getaffinity(0, sizeof current, &current) == 0 && CPU_EQUAL(&current, saved))
      *resume = sched_setaffinity(0, sizeof current, fast) == 0;
  }
};

inline ClonePlacement before_clone() {
  return ClonePlacement(owner.load(std::memory_order_acquire));
}

// A drag extension can keep the placement across iterations. Cancel may
// clear the deadline after that decision but before this load. Restore
// before sleeping indefinitely, with the lock released for the wait.
inline uint32_t watch_deadline(auto& placement) {
  const uint32_t end = until->load();
  if (!end) {
    std::lock_guard guard(placement.lock);
    placement.restore();
  }
  return end;
}

// Sleep in SpringBoard itself. No foreign TID to look up or reuse, no polling,
// and a bounded wait even on a long press that never produces a swap.
inline void* watch(void* arg) {
  auto& p = *static_cast<Placement*>(arg);
  for (;;) {
    uint32_t end = watch_deadline(p);
    if (!end) {
      shm::wait_raw(until, 0, -1);
      continue;
    }
    {
      std::lock_guard guard(p.lock);
      if (p.enabled && (!p.backboard || !cd_page || !cd_read(&cd_page->capped)) &&
          remaining(end, now_ms()) && until->load() == end) {
        if (!p.placed && p.place_tid(p.main, p.saved, p.fast, p.placed) && p.backboard && cd_page)
          cd_add(&cd_page->placements, 1);
        if (p.backboard) p.place_workers();
      }
    }
    while (until->load() == end) {
      uint32_t left = remaining(end, now_ms());
      if (!left) break;
      shm::wait_raw(until, end, left * 1000000LL);
    }
    std::lock_guard guard(p.lock);
    if (continuous_drag && remaining(until->load(), now_ms())) continue;
    p.restore();
    until->compare_exchange_strong(end, 0);
  }
}

}  // namespace idroid::home_cores
