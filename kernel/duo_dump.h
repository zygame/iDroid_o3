// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once
#include <errno.h>
#include <linux/futex.h>
#include "duo_cadence.h"

// Process-lifetime workers sleep on the shared generation. Take the follow-up
// sample only while presentation is still stalled. Never hold a display lock.
template<class Sample>
inline void cd_watch_dumps(Sample sample) {
  auto* gen = &cd_page->dump_gen;
  uint32_t seen = 0;
  for (;;) {
    const uint32_t current = __atomic_load_n(gen, __ATOMIC_ACQUIRE);
    if (current == seen) {
      if (syscall(SYS_futex, gen, FUTEX_WAIT, seen, nullptr, nullptr, 0) < 0 &&
          errno != EAGAIN && errno != EINTR) return;
      continue;
    }
    seen = current;
    const auto when = cd_read(&cd_page->dump_ns);
    if (cd_read(&cd_page->last[CD_GLASS]) > when) continue;
    sample(seen, 1);
    timespec delay{1, 0};
    while (nanosleep(&delay, &delay) < 0 && errno == EINTR) {}
    if (__atomic_load_n(gen, __ATOMIC_ACQUIRE) == seen &&
        cd_read(&cd_page->last[CD_GLASS]) <= when) sample(seen, 2);
  }
}
