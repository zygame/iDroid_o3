// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

// One private, fresh mapping per Duo boot. No guest ABI changes or per-frame
// IPC. Addresses stay local. All clocks are CLOCK_MONOTONIC nanoseconds.
#include <fcntl.h>
#include <stdint.h>
#include <stdlib.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>
#include <time.h>
#include <string.h>
#include <stdio.h>
#ifdef __linux__
#include <sys/syscall.h>
#endif

enum { CD_BEGIN, CD_ASK, CD_QUEUE, CD_HOST, CD_SUBMIT, CD_GLASS, CD_STAGES };
enum { CD_DEFER, CD_ACQUIRE, CD_TO_GLASS, CD_LISTENER, CD_PICTURE, CD_TO_LATCH, CD_FROM_LATCH, CD_DESIRED,
       CD_PRELOCK, CD_LOCK, CD_POST, CD_DRAW, CD_SWAP_WALL, CD_SWAP_CPU, CD_INTER_SWAP, CD_QUEUE_WAIT, CD_PAIR_WALL, CD_PAIR_GAP,
       CD_COPY_REPLY, CD_COPY_WAKE, CD_DELAYS };
enum { CD_WINDOWS = 64, CD_RATES = 4, CD_MAGIC = 0x43443142, CD_AUTO = 0, CD_BACKBOARD = 4,
       CD_NO_TARGET = 6, CD_INNER_FAST = 7, CD_COMBINED = 8, CD_BUCKETS = CD_RATES * 4 };
struct CdWindow {
  uint64_t start, end, bucket;
};
struct CdMetric {
  uint64_t count, ns, over22, over33;
};
struct CdBucket {
  struct CdMetric gap[CD_STAGES], delay[CD_DELAYS];
  uint64_t skips, admissions;
  uint64_t stalls[4], longest, overlap;
  uint64_t depth[4], untimed;
};
enum { CD_PRESS_MS = 280, CD_TAP_MS = 600 };
struct CdTap {
  uint64_t lift, pending, count, samples, over100, total_ns;
};
// Diagnostic build. Keep the history before the first stall even if the
// display recovers. Names are fixed ASCII tags, never guest strings.
enum { CD_ROWS = 8192 };
struct CdRow {
  uint64_t seq, ns, thread, tag, a, b, c, d;
};
struct CdHistory {
  uint64_t next;
  struct CdRow rows[CD_ROWS];
};
struct CdPage {
  uint64_t magic, trial, kernel_hz, gpu, capped;
  // Mode requests include no-op changes. Count boundaries even if a switch never finishes.
  uint64_t mode_sent, mode_received, mode_locked, mode_returned;
  uint64_t resized, late_draw, missed_draw;
  uint64_t yuv_layers, zero_uv_grid, yuv_over33;
  uint64_t gpu_pid, tight, trims, yuv_alloc[4];
  uint64_t latest, inner, backboard, placements;
  struct CdWindow window[CD_WINDOWS];
  struct CdBucket bucket[CD_BUCKETS];
  uint64_t last[CD_STAGES];
  struct CdTap taps[2];
  uint64_t hidden_pace_skips, stale_copies_skipped;
  uint64_t compositor_placements, tap_boosts, warm_resumes;
  uint64_t panel_epoch, unfold_ns, unfolds, unfold_boosts, unfold_limited;
  uint64_t inner_no_ids, inner_filtered;
  uint64_t dump_ns, dump_frames, swap_tid;
  uint32_t dump_gen, reserved;
  uint64_t opening_ns, closed_ns;
  uint64_t inner_size;  // width in high word, height in low word
  struct CdHistory history[3];
  uint64_t inner_queued_ns, cover_off_ns;
  uint64_t visible_begins, visible_glass, refresh_reads, refresh_min, refresh_max;
  uint64_t last_target[2], target_gaps[2][4];
  uint64_t heartbeat[2], heartbeat_entries[2];
  uint64_t targets_removed, inner_immediate, inner_early_timeout;
  uint64_t apt_env_one[2], apt_entries[2];
};

#ifdef __cplusplus
inline CdPage* cd_page = nullptr;
#else
// The APK swaps its mapping under interval_lock. Host and kernel attach
// before worker creation and keep their own mappings until process exit.
static struct CdPage* cd_page;
#endif

static inline uint64_t cd_read(const uint64_t* p) { return __atomic_load_n(p, __ATOMIC_ACQUIRE); }
static inline void cd_write(uint64_t* p, uint64_t v) { __atomic_store_n(p, v, __ATOMIC_RELEASE); }
static inline void cd_add(uint64_t* p, uint64_t v) { __atomic_fetch_add(p, v, __ATOMIC_RELAXED); }

static inline uint64_t cd_clock_ns(void) {
  struct timespec t;
  clock_gettime(CLOCK_MONOTONIC, &t);
  return (uint64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

// Multiple processes write here. Never wait for another writer, including a
// process killed halfway through a row. Readers skip torn or overwritten rows.
static inline void cd_record_row(struct CdHistory* h, uint64_t now, const char* tag,
                             uint64_t a, uint64_t b, uint64_t c, uint64_t d) {
  uint64_t n = __atomic_add_fetch(&h->next, 1, __ATOMIC_RELAXED);
  struct CdRow* r = &h->rows[n % CD_ROWS];
  uint64_t prev = cd_read(&r->seq);
  if (prev >= n || !__atomic_compare_exchange_n(&r->seq, &prev, UINT64_MAX, 0,
                                                 __ATOMIC_ACQ_REL, __ATOMIC_RELAXED)) return;
  uint64_t word = 0;
  memcpy(&word, tag, strlen(tag) < 8 ? strlen(tag) : 8);
  cd_write(&r->ns, now);
  uint64_t thread = (uint64_t)getpid() << 32;
#ifdef SYS_gettid
  thread |= (uint32_t)syscall(SYS_gettid);
#endif
  cd_write(&r->thread, thread);
  cd_write(&r->tag, word);
  cd_write(&r->a, a);
  cd_write(&r->b, b);
  cd_write(&r->c, c);
  cd_write(&r->d, d);
  cd_write(&r->seq, n);
}

// Keep panel transitions independently of the busy texture and stall rings.
static inline void cd_panel(const char* tag, uint64_t a, uint64_t b, uint64_t c, uint64_t d) {
  if (cd_page) cd_record_row(&cd_page->history[2], cd_clock_ns(), tag, a, b, c, d);
}

// Count only consecutive, plausible targets on the visible panel. Split at
// the midpoints between 120 Hz beats. Never turn an idle gap into a slow frame.
static inline void cd_target(unsigned display, uint64_t target, int shown) {
  if (!cd_page || display > 1) return;
  uint64_t prev = __atomic_exchange_n(&cd_page->last_target[display], shown ? target : 0, __ATOMIC_RELAXED);
  if (!shown || !prev || target <= prev || target - prev >= 100000000ULL) return;
  const uint64_t gap = target - prev;
  unsigned bin = gap < 12500000 ? 0 : gap < 20833333 ? 1 : gap < 29166667 ? 2 : 3;
  cd_add(&cd_page->target_gaps[display][bin], 1);
}

static inline void cd_trace(const char* tag, uint64_t a, uint64_t b, uint64_t c, uint64_t d) {
  if (!cd_page) return;
  const uint64_t now = cd_clock_ns();
  cd_record_row(&cd_page->history[__atomic_load_n(&cd_page->dump_gen, __ATOMIC_ACQUIRE) != 0],
            now, tag, a, b, c, d);
  const uint64_t start = cd_read(&cd_page->unfold_ns);
  if (start && now >= start && now - start < 3000000000ULL &&
      (!strcmp(tag, "begin") || !strcmp(tag, "queue") || !strcmp(tag, "copyDone") ||
       !strcmp(tag, "glass")))
    cd_record_row(&cd_page->history[2], now, tag, a, b, c, d);
}

// Only called from the foreground touch stall detector under interval_lock.
static inline int cd_request_dump(uint64_t now, uint64_t frames) {
  if (!cd_page || !frames) return 0;
  const uint64_t last = cd_read(&cd_page->dump_ns);
  if (last && (now < last + 60000000000ULL || frames == cd_read(&cd_page->dump_frames))) return 0;
  cd_trace("stall", frames, cd_read(&cd_page->last[CD_BEGIN]), cd_read(&cd_page->last[CD_QUEUE]),
           cd_read(&cd_page->last[CD_GLASS]));
  cd_panel("stall", frames, cd_read(&cd_page->last[CD_BEGIN]), cd_read(&cd_page->last[CD_QUEUE]),
           cd_read(&cd_page->last[CD_GLASS]));
  cd_write(&cd_page->dump_frames, frames);
  cd_write(&cd_page->dump_ns, now);
  __atomic_add_fetch(&cd_page->dump_gen, 1, __ATOMIC_RELEASE);
  return 1;
}

static inline void cd_format(const struct CdHistory* h, char* buf, size_t size) {
  int used = snprintf(buf, size, "seq,monotonic_ns,pid,tid,event,a,b,c,d\n");
  uint64_t end = cd_read(&h->next);
  for (uint64_t i = end > CD_ROWS ? end - CD_ROWS : 0; i < end && used >= 0 && (size_t)used < size; ++i) {
    const struct CdRow* r = &h->rows[(i + 1) % CD_ROWS];
    if (cd_read(&r->seq) != i + 1) continue;
    unsigned long long ns = cd_read(&r->ns), thread = cd_read(&r->thread);
    uint64_t tag = cd_read(&r->tag);
    unsigned long long a = cd_read(&r->a), b = cd_read(&r->b), c = cd_read(&r->c), d = cd_read(&r->d);
    __atomic_thread_fence(__ATOMIC_ACQUIRE);
    if (cd_read(&r->seq) != i + 1) continue;
    int n = snprintf(buf + used, size - used, "%llu,%llu,%u,%u,%.8s,%llu,%llu,%llu,%llu\n",
                     (unsigned long long)(i + 1), ns, (unsigned)(thread >> 32), (unsigned)thread,
                     (const char*)&tag, a, b, c, d);
    if (n < 0) break;
    used += n;
  }
}

static inline int cd_backboard_trial(uint64_t trial) {
  return trial == CD_BACKBOARD || trial == CD_NO_TARGET || trial == CD_INNER_FAST || trial == CD_COMBINED;
}

static inline int cd_valid_trial(uint64_t trial) {
  return trial == CD_AUTO || cd_backboard_trial(trial);
}

static inline struct CdPage* cd_map(const char* path) {
  if (!path || !*path) return NULL;
  int fd = open(path, O_RDWR | O_CLOEXEC | O_NOFOLLOW);
  if (fd < 0) return NULL;
  struct stat st;
  void* mem = MAP_FAILED;
  if (!fstat(fd, &st) && S_ISREG(st.st_mode) && st.st_uid == getuid() &&
      st.st_size == (off_t)sizeof(struct CdPage))
    mem = mmap(NULL, sizeof(struct CdPage), PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
  close(fd);
  if (mem == MAP_FAILED) return NULL;
  struct CdPage* p = (struct CdPage*)mem;
  if (cd_read(&p->magic) == CD_MAGIC && cd_valid_trial(cd_read(&p->trial))) return p;
  munmap(mem, sizeof(*p));
  return NULL;
}

// Enter only below 12%, with hysteresis to keep near-threshold allocations stable.
static inline int cd_tight(long total, long available, int previous) {
  if (total <= 0 || available < 0 || available > total) return 0;
  return (double)available / total < (previous ? 0.16 : 0.12);
}

static inline int cd_rate(int hz) {
  return hz == 120 ? 0 : hz == 90 ? 1 : hz == 60 ? 2 : 3;
}

// Serialized by the APK. Split an ongoing drag when the accepted rate changes.
// Retain preceding windows so a late fence still belongs to its own gesture.
static inline void cd_motion(uint64_t now, int kind, int hz) {
  if (!cd_page) return;
  uint64_t i = cd_read(&cd_page->latest);
  struct CdWindow* w = &cd_page->window[i % CD_WINDOWS];
  uint64_t bucket = (cd_read(&cd_page->inner) ? 2 * CD_RATES : 0) + (kind == 2 ? CD_RATES : 0) + cd_rate(hz);
  if (kind == 1 && now < cd_read(&w->end) && cd_read(&w->bucket) == bucket) {
    cd_write(&w->end, now + 40000000);
    return;
  }
  if (cd_read(&w->end) > now) cd_write(&w->end, now);
  if (!kind) return;
  w = &cd_page->window[(i + 1) % CD_WINDOWS];
  cd_write(&w->start, 0);
  cd_write(&w->bucket, bucket);
  cd_write(&w->end, now + (kind == 1 ? 40000000 : 240000000));
  cd_write(&w->start, now);
  cd_write(&cd_page->latest, i + 1);
}

static inline struct CdBucket* cd_at(uint64_t from, uint64_t to) {
  if (!cd_page || !from || to < from) return NULL;
  uint64_t i = cd_read(&cd_page->latest);
  for (unsigned n = 0; n < CD_WINDOWS && i > n; ++n) {
    const struct CdWindow* w = &cd_page->window[(i - n) % CD_WINDOWS];
    uint64_t start = cd_read(&w->start);
    if (!start || to < start) continue;
    uint64_t b = cd_read(&w->bucket);
    if (b >= CD_BUCKETS || from < start || to >= cd_read(&w->end) || start != cd_read(&w->start))
      return NULL;
    return &cd_page->bucket[b];
  }
  return NULL;
}

// Only the interactive Duo trials. A cap arriving after lift also cancels short pacing.
static inline int cd_interactive(void) {
  return cd_page && cd_backboard_trial(cd_read(&cd_page->trial)) && !cd_read(&cd_page->capped) &&
         cd_read(&cd_page->kernel_hz) == 120;
}

// I uses G's untimed submission on both panels. H's queue and resize
// checks are independent of presentation targets and only apply to the inner panel.
static inline int cd_no_target(void) {
  if (!cd_interactive()) return 0;
  const uint64_t trial = cd_read(&cd_page->trial);
  return trial == CD_NO_TARGET || trial == CD_COMBINED;
}

static inline int cd_inner_fast(int display) {
  if (display != 1 || !cd_interactive() || !cd_read(&cd_page->inner)) return 0;
  const uint64_t trial = cd_read(&cd_page->trial);
  return trial == CD_INNER_FAST || trial == CD_COMBINED;
}

// A closing transition can temporarily power off the cover after its first
// frame. Give subsequent swaps a bounded grace period, without sleeping.
static inline int cd_cover_grace(uint64_t now) {
  if (!cd_interactive()) return 0;
  const uint64_t closed = cd_read(&cd_page->closed_ns);
  if (!closed || now < closed) return 0;
  if (now - closed < 1000000000ULL) return 1;
  // Only an off edge during the original grace can add time (at most 500 ms).
  const uint64_t off = cd_read(&cd_page->cover_off_ns);
  return off >= closed && off - closed < 1000000000ULL && now - off < 500000000ULL;
}

// A previous panel's present fence may arrive after newer frames.
// Preserve the completion, but report an unknown time to the host.
static inline int64_t cd_glass_time(int64_t stamp, int64_t last, uint32_t gen, uint32_t prior) {
  return gen == prior && stamp > 0 && stamp < last ? 0 : stamp;
}

static inline int cd_since_unfold(uint64_t now, uint64_t window) {
  if (!cd_interactive()) return 0;
  const uint64_t start = cd_read(&cd_page->unfold_ns);
  return start && now >= start && now - start < window;
}

// Only skip the resize grace when another inner picture has already
// entered the queue. This says nothing about either producer's readiness.
static inline int cd_inner_successor(uint64_t queued, uint64_t now) {
  if (!queued || !cd_since_unfold(now, 3000000000ULL) || !cd_read(&cd_page->inner)) return 0;
  const uint64_t latest = cd_read(&cd_page->inner_queued_ns);
  return latest > queued && latest <= now;
}

// During the panel transition avoid a burst of widget exits and relaunches.
// Keep the normal RAM-pressure budget and suspended-app policy independent.
static inline int cd_unfold_limit(uint64_t now, int hidden, long pct, long floor_pct) {
  return !hidden && pct >= floor_pct && cd_since_unfold(now, 16000000000ULL) &&
         !cd_read(&cd_page->tight);
}

// One primary contact. A new press, cancellation or panel change invalidates both panels.
static inline void cd_clear_tap(void) {
  if (!cd_page) return;
  for (int i = 0; i < 2; ++i) {
    cd_write(&cd_page->taps[i].pending, 0);
    cd_write(&cd_page->taps[i].lift, 0);
  }
}

static inline void cd_tap_lift(int display, uint64_t ns) {
  struct CdTap* tap = &cd_page->taps[display];
  cd_write(&tap->lift, ns);
  cd_write(&tap->pending, ns);
  cd_add(&tap->count, 1);
  cd_panel("tapLift", display, ns, cd_read(&cd_page->last[CD_BEGIN]), cd_read(&cd_page->last[CD_GLASS]));
}

static inline int cd_tap_pace(int display, uint64_t queued, uint64_t now) {
  if (!cd_interactive()) return 0;
  uint64_t lift = cd_read(&cd_page->taps[display].lift);
  return lift && queued >= lift && now >= queued && now - lift < CD_TAP_MS * 1000000ULL;
}

// This is the next visible SwapBegin, which may still belong to a previous animation.
static inline void cd_tap_begin(int display, uint64_t now) {
  struct CdTap* tap = &cd_page->taps[display];
  uint64_t lift = cd_read(&tap->pending);
  if (!lift || now < lift || !__atomic_compare_exchange_n(&tap->pending, &lift, 0, 0,
                                                          __ATOMIC_RELAXED, __ATOMIC_RELAXED)) return;
  cd_panel("tapBegin", display, lift, now, now - lift);
  if (now - lift > 1000000000) return;  // no frame during the interaction
  cd_add(&tap->samples, 1);
  cd_add(&tap->total_ns, now - lift);
  if (now - lift > 100000000) cd_add(&tap->over100, 1);
}

// The app drops requested presentation times under a real 60 Hz cap.
// Restrict the interactive trials to the panel and rate that the touch was recorded on.
static inline int cd_short_pace(const struct CdBucket* motion, int display) {
  if (!motion || !cd_interactive()) return 0;
  const struct CdBucket* drag = &cd_page->bucket[(display == 1 ? 2 : 0) * CD_RATES + cd_rate(120)];
  return motion == drag || motion == drag + CD_RATES;
}

static inline void cd_record(struct CdMetric* m, uint64_t delta) {
  cd_add(&m->count, 1);
  cd_add(&m->ns, delta);
  if (delta > 22500000) cd_add(&m->over22, 1);
  if (delta > 33333333) cd_add(&m->over33, 1);
}

// App only, under interval_lock. Count a completed glass gap once per
// affected bucket even if it spans multiple gestures. The overlap counter
// excludes idle portions. Never count the wait before the first touch.
static inline void cd_stall(uint64_t prev, uint64_t now) {
  if (!prev || now <= prev || now - prev <= 100000000) return;
  const uint64_t limits[] = {100000000, 250000000, 500000000, 1000000000};
  uint64_t age[CD_BUCKETS] = {0}, last[CD_BUCKETS] = {0};
  uint64_t latest = cd_read(&cd_page->latest);
  for (unsigned n = 0; n < CD_WINDOWS && n < latest; ++n) {
    const struct CdWindow* w = &cd_page->window[(latest - n) % CD_WINDOWS];
    uint64_t start = cd_read(&w->start), end = cd_read(&w->end), i = cd_read(&w->bucket);
    if (end <= prev) break;
    if (start >= now || i >= CD_BUCKETS) continue;
    if (start < prev) start = prev;
    if (end > now) end = now;
    if (end <= start) continue;
    struct CdBucket* b = &cd_page->bucket[i];
    cd_add(&b->overlap, end - start);
    // Exclude idle time after the last gesture, too. Keep the span
    // between successive attempts during a single unbroken freeze.
    if (!last[i]) last[i] = end;
    age[i] = last[i] - start;
  }
  for (unsigned i = 0; i < CD_BUCKETS; ++i) {
    if (!age[i]) continue;
    struct CdBucket* b = &cd_page->bucket[i];
    for (unsigned j = 0; j < 4; ++j)
      if (age[i] > limits[j]) cd_add(&b->stalls[j], 1);
    if (age[i] > cd_read(&b->longest)) cd_write(&b->longest, age[i]);
  }
}

static inline void cd_tick(int stage, uint64_t now) {
  if (!cd_page || !now) return;
  uint64_t* last = &cd_page->last[stage];
  uint64_t prev = cd_read(last);
  // Do not count duplicate glass times, reversed timestamps or racing producers.
  if (prev >= now || !__atomic_compare_exchange_n(last, &prev, now, 0, __ATOMIC_RELAXED, __ATOMIC_RELAXED))
    return;
  if (stage == CD_GLASS) cd_stall(prev, now);
  struct CdBucket* b = cd_at(prev, now);
  if (b) cd_record(&b->gap[stage], now - prev);
}

static inline void cd_delay(int stage, uint64_t start, uint64_t end) {
  struct CdBucket* b = cd_at(start, start);
  if (b && end >= start) cd_record(&b->delay[stage], end - start);
}

#ifdef __cplusplus
// Process-local, one ring per display. A thread handoff is common. Drop a
// colliding sample rather than blocking the compositor or mixing CPU clocks.
struct CdPairs {
  struct Slot { uint64_t time = 0; uint32_t id = 0, worker = 0; bool busy = false; };
  Slot slots[32]{};
  uint64_t last_end = 0;

  void begin(uint32_t id, uint64_t now, uint32_t worker = 0) {
    Slot& s = slots[id % 32];
    if (__atomic_test_and_set(&s.busy, __ATOMIC_ACQUIRE)) return;
    s.id = id;
    s.time = now;
    s.worker = worker;
    __atomic_clear(&s.busy, __ATOMIC_RELEASE);
    uint64_t prev = __atomic_exchange_n(&last_end, 0, __ATOMIC_ACQ_REL);
    if (auto* b = cd_at(prev, now)) cd_record(&b->delay[CD_PAIR_GAP], now - prev);
  }

  uint64_t finish(uint32_t id, uint64_t now, uint64_t entered = 0) {
    Slot& s = slots[id % 32];
    if (__atomic_test_and_set(&s.busy, __ATOMIC_ACQUIRE)) return 0;
    uint64_t start = s.id == id ? s.time : 0;
    const uint32_t worker = s.worker;
    if (start) s.time = 0;
    __atomic_clear(&s.busy, __ATOMIC_RELEASE);
    if (!start || now < start) return 0;
    if (now - start >= 100000000ULL && entered >= start && entered <= now)
      cd_panel("swapPart", id, worker, entered - start, now - entered);
    cd_write(&last_end, now);
    if (auto* b = cd_at(start, now)) cd_record(&b->delay[CD_PAIR_WALL], now - start);
    return now - start;
  }
};

// A SwapBegin on the compositor thread and its matching SwapEnd. Do not
// subtract another thread's CPU clock or bridge an idle gap between gestures.
struct CdSwapTrace {
  uint64_t start = 0, cpu = 0, end = 0;
  uint32_t id = 0;

  void begin(uint32_t swap, uint64_t now, uint64_t thread_ns) {
    if (auto* bucket = cd_at(end, now)) cd_record(&bucket->delay[CD_INTER_SWAP], now - end);
    id = swap;
    start = now;
    cpu = thread_ns;
    end = 0;
  }

  void finish(uint32_t swap, uint64_t now, uint64_t thread_ns) {
    if (swap == id && start) {
      if (auto* bucket = cd_at(start, now)) {
        cd_record(&bucket->delay[CD_SWAP_WALL], now - start);
        if (cpu && thread_ns >= cpu)
          cd_record(&bucket->delay[CD_SWAP_CPU], thread_ns - cpu);
      }
      end = now;
    } else {
      end = 0;
    }
    start = 0;
  }
};
#endif
