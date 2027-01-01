// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

#include "../../kernel/duo_cadence.h"

// The guest records the original Android event time and clears pending at
// the next visible begin, a new press or cancellation. Reject stale callbacks.
static inline uint64_t cd_warm_tap_pending(uint64_t now, uint64_t lift) {
  if (!lift || now < lift || now - lift < 180000000ULL ||
      now - lift > (CD_TAP_MS - CD_PRESS_MS) * 1000000ULL || !cd_interactive()) return 0;
  const unsigned display = cd_read(&cd_page->inner) != 0;
  if (cd_read(&cd_page->taps[display].pending) != lift) return 0;

  // warm_resumes counts only a subset of task holds. Match the GPU host's
  // accepted warm registration instead. Bound the scan and skip racing rows.
  const struct CdHistory* h = &cd_page->history[__atomic_load_n(&cd_page->dump_gen, __ATOMIC_ACQUIRE) != 0];
  const uint64_t end = cd_read(&h->next);
  for (uint64_t i = end; i && end - i < 64; --i) {
    const struct CdRow* row = &h->rows[i % CD_ROWS];
    if (cd_read(&row->seq) != i) continue;
    const uint64_t tag = cd_read(&row->tag);
    if (memcmp(&tag, "warmDone", 8)) continue;
    const uint64_t stamp = cd_read(&row->ns), result = cd_read(&row->b);
    __atomic_thread_fence(__ATOMIC_ACQUIRE);
    if (cd_read(&row->seq) == i && !result && stamp >= lift && stamp <= now) return stamp;
  }
  return 0;
}
