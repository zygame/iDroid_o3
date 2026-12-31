// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

#include <charconv>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <fcntl.h>
#include <limits>
#include <unistd.h>

#include "../../kernel/duo_cadence.h"

// Tracks backboardd compositor worker schedstat deltas (CPU run vs runnable wait)
// across SwapBegin/SwapEnd pairs recorded in CdPage without modifying the guest kernel.
class SwapSchedTracker {
 public:
  struct SchedSample {
    uint64_t run_ns = 0;
    uint64_t wait_ns = 0;
  };

  struct SwapRows {
    bool has_end = false;
    bool has_begin = false;
    int bank = 0;
    uint64_t elapsed_ns = 0;
    uint32_t begin_pid = 0;
    uint32_t begin_tid = 0;
    uint32_t end_pid = 0;
    uint32_t end_tid = 0;
  };

  using ReadFn = bool (*)(uint32_t pid, uint32_t tid, SchedSample* out, int* fd_cache);

  static constexpr uint64_t kUnknownDelta = std::numeric_limits<uint64_t>::max();
  static constexpr uint64_t kDefaultSlowNs = 40000000ULL;
  static constexpr size_t kSlots = 8;
  static constexpr uint64_t kScanRows = 128;

  explicit SwapSchedTracker(ReadFn read_fn = &read_proc_schedstat) : read_fn_(read_fn) {}
  SwapSchedTracker(const SwapSchedTracker&) = delete;
  SwapSchedTracker& operator=(const SwapSchedTracker&) = delete;

  ~SwapSchedTracker() {
    for (size_t i = 0; i < kSlots; ++i) {
      if (slots_[i].fd >= 0) {
        ::close(slots_[i].fd);
        slots_[i].fd = -1;
      }
    }
  }

  static bool parse_schedstat(const char* buf, size_t n, SchedSample* out) {
    if (!buf || !out || n == 0) return false;
    const char* const end = buf + n;
    uint64_t run_ns = 0;
    uint64_t wait_ns = 0;
    const std::from_chars_result r1 = std::from_chars(buf, end, run_ns);
    if (r1.ec != std::errc{} || r1.ptr == end || *r1.ptr != ' ') return false;
    const char* const p = r1.ptr + 1;
    if (p == end || *p < '0' || *p > '9') return false;
    const std::from_chars_result r2 = std::from_chars(p, end, wait_ns);
    if (r2.ec != std::errc{} || r2.ptr == end ||
        (*r2.ptr != ' ' && *r2.ptr != '\n' && *r2.ptr != '\r')) {
      return false;
    }
    out->run_ns = run_ns;
    out->wait_ns = wait_ns;
    return true;
  }

  static bool read_proc_schedstat(uint32_t pid, uint32_t tid, SchedSample* out, int* fd_cache) {
    if (!out || !tid) return false;
    int fd = fd_cache ? *fd_cache : -1;
    if (fd < 0) {
      char path[64];
      if (pid) {
        snprintf(path, sizeof path, "/proc/%u/task/%u/schedstat", pid, tid);
      } else {
        snprintf(path, sizeof path, "/proc/%u/schedstat", tid);
      }
      fd = ::open(path, O_RDONLY | O_CLOEXEC);
    }
    if (fd < 0) {
      if (fd_cache) *fd_cache = -1;
      return false;
    }
    char buf[128];
    const ssize_t n = ::pread(fd, buf, sizeof buf, 0);
    const bool ok = n > 0 && parse_schedstat(buf, static_cast<size_t>(n), out);
    if (ok && fd_cache) {
      *fd_cache = fd;
    } else {
      ::close(fd);
      if (fd_cache) *fd_cache = -1;
    }
    return ok;
  }

  static bool find_swap_rows(const CdPage* page, uint32_t swap_id, SwapRows* out) {
    if (!page || !swap_id || !out) return false;
    *out = {};
    const int bank = __atomic_load_n(&page->dump_gen, __ATOMIC_ACQUIRE) != 0 ? 1 : 0;
    const CdHistory* h = &page->history[bank];
    const uint64_t end = cd_read(&h->next);
    const uint64_t start = end > kScanRows ? end - kScanRows : 0;
    uint64_t end_tag = 0;
    uint64_t begin_tag = 0;
    memcpy(&end_tag, "end\0\0\0\0\0", 8);
    memcpy(&begin_tag, "begin\0\0\0", 8);
    for (uint64_t i = end; i > start; --i) {
      const CdRow* r = &h->rows[i % CD_ROWS];
      if (cd_read(&r->seq) != i) continue;
      const uint64_t tag = cd_read(&r->tag);
      const uint64_t b = cd_read(&r->b);
      if (b != swap_id || (tag != end_tag && tag != begin_tag)) continue;
      const uint64_t thread = cd_read(&r->thread);
      const uint64_t c = cd_read(&r->c);
      __atomic_thread_fence(__ATOMIC_ACQUIRE);
      if (cd_read(&r->seq) != i) continue;
      if (tag == end_tag && !out->has_end) {
        out->has_end = true;
        out->bank = bank;
        out->elapsed_ns = c;
        out->end_pid = static_cast<uint32_t>(thread >> 32);
        out->end_tid = static_cast<uint32_t>(thread);
      } else if (tag == begin_tag && !out->has_begin) {
        out->has_begin = true;
        out->begin_pid = static_cast<uint32_t>(thread >> 32);
        out->begin_tid = static_cast<uint32_t>(thread);
      }
      if (out->has_end && out->has_begin) break;
    }
    return out->has_end;
  }

  bool note_swap(CdPage* page, uint32_t swap_id, uint64_t slow_threshold_ns = kDefaultSlowNs) {
    if (!page || !swap_id || !read_fn_) return false;
    SwapRows rows;
    if (!find_swap_rows(page, swap_id, &rows)) return false;

    uint64_t end_d_run = kUnknownDelta;
    uint64_t end_d_wait = kUnknownDelta;
    sample_delta(rows.end_pid, rows.end_tid, &end_d_run, &end_d_wait);

    uint64_t begin_d_run = kUnknownDelta;
    uint64_t begin_d_wait = kUnknownDelta;
    const bool split = rows.begin_tid != 0 && rows.begin_tid != rows.end_tid;
    if (split) {
      sample_delta(rows.begin_pid, rows.begin_tid, &begin_d_run, &begin_d_wait);
    }

    if (rows.elapsed_ns < slow_threshold_ns) return false;
    const uint64_t now = cd_clock_ns();
    const uint64_t tids = (static_cast<uint64_t>(rows.begin_tid) << 32) | rows.end_tid;
    cd_record_row(&page->history[rows.bank], now, "bbSched", swap_id, rows.elapsed_ns, end_d_run,
                  end_d_wait);
    cd_record_row(&page->history[2], now, "bbSched", swap_id, tids, end_d_run, end_d_wait);
    if (split) {
      cd_record_row(&page->history[2], now, "bbSchedB", swap_id, rows.elapsed_ns, begin_d_run,
                    begin_d_wait);
    }
    return true;
  }

 private:
  struct Slot {
    uint32_t pid = 0;
    uint32_t tid = 0;
    int fd = -1;
    bool has_prev = false;
    uint64_t prev_run_ns = 0;
    uint64_t prev_wait_ns = 0;
    uint64_t used_seq = 0;
  };

  void sample_delta(uint32_t pid, uint32_t tid, uint64_t* out_d_run, uint64_t* out_d_wait) {
    *out_d_run = kUnknownDelta;
    *out_d_wait = kUnknownDelta;
    if (!tid) return;

    size_t idx = 0;
    bool hit = false;
    for (size_t i = 0; i < kSlots; ++i) {
      if (slots_[i].tid == tid) {
        idx = i;
        hit = true;
        break;
      }
      if (slots_[i].used_seq < slots_[idx].used_seq) {
        idx = i;
      }
    }

    Slot& slot = slots_[idx];
    if (!hit || slot.pid != pid) {
      if (slot.fd >= 0) {
        ::close(slot.fd);
        slot.fd = -1;
      }
      slot.pid = pid;
      slot.tid = tid;
      slot.has_prev = false;
      slot.prev_run_ns = 0;
      slot.prev_wait_ns = 0;
    }
    slot.used_seq = ++use_seq_;

    SchedSample cur;
    if (!read_fn_(pid, tid, &cur, &slot.fd)) {
      slot.has_prev = false;
      return;
    }
    if (slot.has_prev && cur.run_ns >= slot.prev_run_ns && cur.wait_ns >= slot.prev_wait_ns) {
      *out_d_run = cur.run_ns - slot.prev_run_ns;
      *out_d_wait = cur.wait_ns - slot.prev_wait_ns;
    }
    slot.prev_run_ns = cur.run_ns;
    slot.prev_wait_ns = cur.wait_ns;
    slot.has_prev = true;
  }

  ReadFn read_fn_;
  uint64_t use_seq_ = 0;
  Slot slots_[kSlots];
};
