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
constexpr uint32_t kSwipeMs = 240;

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
      tap = phase == 2 && down && ns >= down && ns - down <= 200000000 &&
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
  return end && left <= kSwipeMs ? left : 0;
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
  // A short tap can launch a scene well after the ordinary 80 ms placement ends.
  // Share the fling's hard deadline without counting the tap as a fling.
  if (continuous_drag && primary.tap && cd_page) {
    // Measure A as well so a control boot can be compared with E.
    if (cd_interactive()) duration = kSwipeMs;
    cd_tap_lift(cd_read(&cd_page->inner) != 0, ns);
  }
  if (touch_starts(phase)) begin(duration);
  else if (touch_cancels(phase)) end();
  else if (continuous_drag && renew_drag(phase, remaining(until->load(), now_ms()))) begin(kLimitMs);
}

inline bool choose(const cpu_topo::Info& info, const cpu_set_t& allowed, cpu_set_t* fast) {
  if (!info.heterogeneous) return false;
  CPU_AND(fast, &allowed, &info.p_mask);
  return CPU_COUNT(fast) >= 2 && !CPU_EQUAL(fast, &allowed);
}

struct Placement {
  std::mutex lock;
  const pid_t main = getpid();
  cpu_set_t saved{}, fast{};
  bool enabled = true, placed = false, backboard = false;

  void restore() {
    if (!placed) return;
    cpu_set_t current{};
    // Leave an intervening change of cpuset or affinity alone.
    if ((sched_getaffinity(main, sizeof current, &current) || CPU_EQUAL(&current, &fast)) &&
        sched_setaffinity(main, sizeof saved, &saved) != 0) {
      // Do not overwrite the original mask on the next touch.
      logf("home-cores: cannot restore affinity (errno %d)", errno);
      return;
    }
    placed = false;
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
  if (!selected) p->restore();
  return false;
}

// A child inherits its creator's affinity. End the placement before cloning
// a thread or process and keep the watcher out until creation has finished.
inline std::unique_lock<std::mutex> before_clone() {
  auto* p = owner.load();
  if (!p || p->main != gettid()) return {};
  std::unique_lock guard(p->lock);
  p->restore();
  return guard;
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
      if (p.enabled && !p.placed && (!p.backboard || !cd_read(&cd_page->capped)) &&
          remaining(end, now_ms()) && until->load() == end &&
          !sched_getaffinity(p.main, sizeof p.saved, &p.saved) &&
          choose(cpu_topo::info(), p.saved, &p.fast)) {
        p.placed = sched_setaffinity(p.main, sizeof p.fast, &p.fast) == 0;
        if (p.placed && p.backboard) cd_add(&cd_page->placements, 1);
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
