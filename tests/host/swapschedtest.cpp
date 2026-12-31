// SPDX-License-Identifier: GPL-3.0-or-later
#include "gpu/host/swap_sched.hpp"

#include <cassert>
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fcntl.h>
#include <map>
#include <memory>
#include <poll.h>
#include <string>
#include <unistd.h>
#include <vector>

namespace {

int g_failures = 0;

void check(bool cond, const char* msg, int line) {
  if (!cond) {
    fprintf(stderr, "FAIL line %d: %s\n", line, msg);
    ++g_failures;
  }
}

#define CHECK(cond) check((cond), #cond, __LINE__)

struct FakeState {
  std::map<uint32_t, SwapSchedTracker::SchedSample> samples;
  std::map<uint32_t, int> open_fds;
  bool fail_reads = false;
  bool alloc_pipes = false;
  std::vector<int> created_read_fds;
  std::vector<int> created_write_fds;

  void cleanup_writes() {
    for (int fd : created_write_fds) ::close(fd);
    created_write_fds.clear();
  }
};

FakeState g_fake;

bool fake_read(uint32_t pid, uint32_t tid, SwapSchedTracker::SchedSample* out, int* fd_cache) {
  (void)pid;
  if (g_fake.fail_reads) return false;
  auto it = g_fake.samples.find(tid);
  if (it == g_fake.samples.end()) return false;
  if (g_fake.alloc_pipes && fd_cache && *fd_cache < 0) {
    int p[2] = {-1, -1};
    if (pipe(p) != 0) return false;
    *fd_cache = p[0];
    g_fake.open_fds[tid] = p[0];
    g_fake.created_read_fds.push_back(p[0]);
    g_fake.created_write_fds.push_back(p[1]);
  }
  *out = it->second;
  return true;
}

void write_row(CdHistory* h, const char* tag, uint32_t pid, uint32_t tid,
               uint64_t a, uint64_t b, uint64_t c, uint64_t d) {
  const uint64_t n = __atomic_add_fetch(&h->next, 1, __ATOMIC_RELAXED);
  CdRow* r = &h->rows[n % CD_ROWS];
  uint64_t word = 0;
  const size_t len = strlen(tag);
  memcpy(&word, tag, len < 8 ? len : 8);
  r->ns = 1000 + n;
  r->thread = (static_cast<uint64_t>(pid) << 32) | tid;
  r->tag = word;
  r->a = a;
  r->b = b;
  r->c = c;
  r->d = d;
  r->seq = n;
}

bool find_last_row(const CdHistory* h, const char* tag, CdRow* out) {
  uint64_t want = 0;
  const size_t len = strlen(tag);
  memcpy(&want, tag, len < 8 ? len : 8);
  const uint64_t end = cd_read(&h->next);
  const uint64_t start = end > CD_ROWS ? end - CD_ROWS : 0;
  for (uint64_t i = end; i > start; --i) {
    const CdRow* r = &h->rows[i % CD_ROWS];
    if (r->seq == i && r->tag == want) {
      *out = *r;
      return true;
    }
  }
  return false;
}

void test_parse_schedstat() {
  SwapSchedTracker::SchedSample s;
  const char* v1 = "123456 789012 34\n";
  CHECK(SwapSchedTracker::parse_schedstat(v1, strlen(v1), &s));
  CHECK(s.run_ns == 123456 && s.wait_ns == 789012);

  const char* v2 = "0 42 1\n";
  CHECK(SwapSchedTracker::parse_schedstat(v2, strlen(v2), &s));
  CHECK(s.run_ns == 0 && s.wait_ns == 42);

  const char* v3 = "100 200\n";
  CHECK(SwapSchedTracker::parse_schedstat(v3, strlen(v3), &s));
  CHECK(s.run_ns == 100 && s.wait_ns == 200);

  const char* bad[] = {"", "100\n", "100 200", "abc 200 1\n", "100  200 1\n", "100 -5 1\n"};
  for (const char* b : bad) {
    CHECK(!SwapSchedTracker::parse_schedstat(b, strlen(b), &s));
  }
  CHECK(!SwapSchedTracker::parse_schedstat(nullptr, 10, &s));
  CHECK(!SwapSchedTracker::parse_schedstat(v1, strlen(v1), nullptr));
}

void test_note_swap_deltas_and_banks() {
  g_fake = {};
  auto page = std::make_unique<CdPage>();
  SwapSchedTracker tracker(&fake_read);

  // Fast same-thread swap updates baseline without emitting bbSched.
  g_fake.samples[102] = {1000, 500};
  write_row(&page->history[0], "begin", 50, 102, 1, 10, 0, 1);
  write_row(&page->history[0], "end", 50, 102, 1, 10, 12000000ULL, 999);
  CHECK(!tracker.note_swap(page.get(), 10));
  CdRow row{};
  CHECK(!find_last_row(&page->history[0], "bbSched", &row));
  CHECK(!find_last_row(&page->history[2], "bbSched", &row));

  // Cross-thread slow swap: tid 102 has baseline, tid 101 is first-seen (unknown delta).
  g_fake.samples[101] = {2000, 1000};
  g_fake.samples[102] = {5000, 3000};
  write_row(&page->history[0], "begin", 50, 101, 1, 11, 0, 1);
  write_row(&page->history[0], "end", 50, 102, 1, 11, 45000000ULL, 999);
  CHECK(tracker.note_swap(page.get(), 11));
  CHECK(find_last_row(&page->history[0], "bbSched", &row));
  CHECK(row.a == 11 && row.b == 45000000ULL && row.c == 4000 && row.d == 2500);
  CHECK(find_last_row(&page->history[2], "bbSched", &row));
  CHECK(row.a == 11 && row.b == ((uint64_t{101} << 32) | 102) && row.c == 4000 && row.d == 2500);
  CHECK(find_last_row(&page->history[2], "bbSchedB", &row));
  CHECK(row.a == 11 && row.b == 45000000ULL &&
        row.c == SwapSchedTracker::kUnknownDelta && row.d == SwapSchedTracker::kUnknownDelta);

  // Second slow cross-thread swap computes exact deltas for both workers.
  g_fake.samples[101] = {2500, 4000};
  g_fake.samples[102] = {6000, 9000};
  write_row(&page->history[0], "begin", 50, 101, 1, 12, 0, 1);
  write_row(&page->history[0], "end", 50, 102, 1, 12, 85000000ULL, 999);
  CHECK(tracker.note_swap(page.get(), 12));
  CHECK(find_last_row(&page->history[0], "bbSched", &row));
  CHECK(row.a == 12 && row.b == 85000000ULL && row.c == 1000 && row.d == 6000);
  CHECK(find_last_row(&page->history[2], "bbSchedB", &row));
  CHECK(row.a == 12 && row.b == 85000000ULL && row.c == 500 && row.d == 3000);

  // Backwards counter emits unknown sentinel instead of underflowing.
  g_fake.samples[102] = {100, 200};
  write_row(&page->history[0], "end", 50, 102, 1, 13, 50000000ULL, 999);
  CHECK(tracker.note_swap(page.get(), 13));
  CHECK(find_last_row(&page->history[0], "bbSched", &row));
  CHECK(row.a == 13 && row.c == SwapSchedTracker::kUnknownDelta &&
        row.d == SwapSchedTracker::kUnknownDelta);

  // Missing end row returns false without writing.
  const uint64_t next_before = page->history[0].next;
  CHECK(!tracker.note_swap(page.get(), 9999));
  CHECK(page->history[0].next == next_before);

  // Ring wrap-around past CD_ROWS still finds rows.
  page->history[0].next = CD_ROWS + 3;
  g_fake.samples[102] = {200, 500};
  write_row(&page->history[0], "begin", 50, 102, 1, 20, 0, 1);
  write_row(&page->history[0], "end", 50, 102, 1, 20, 40000000ULL, 999);
  CHECK(tracker.note_swap(page.get(), 20));
  CHECK(find_last_row(&page->history[0], "bbSched", &row));
  CHECK(row.a == 20 && row.c == 100 && row.d == 300);

  // Active bank switch (dump_gen != 0) reads and writes history[1], not history[0].
  const uint64_t bank0_next = page->history[0].next;
  page->dump_gen = 1;
  g_fake.samples[102] = {400, 900};
  write_row(&page->history[1], "end", 50, 102, 1, 30, 60000000ULL, 999);
  CHECK(tracker.note_swap(page.get(), 30));
  CHECK(page->history[0].next == bank0_next);
  CHECK(find_last_row(&page->history[1], "bbSched", &row));
  CHECK(row.a == 30 && row.c == 200 && row.d == 400);
}

void test_lru_fd_eviction_and_dtor() {
  g_fake = {};
  g_fake.alloc_pipes = true;
  auto page = std::make_unique<CdPage>();
  {
    SwapSchedTracker tracker(&fake_read);
    for (uint32_t i = 0; i < 10; ++i) {
      const uint32_t tid = 200 + i;
      g_fake.samples[tid] = {1000 + i, 2000 + i};
      write_row(&page->history[0], "end", 77, tid, 1, 100 + i, 1000000ULL, 0);
      tracker.note_swap(page.get(), 100 + i);
    }
    auto read_end_closed = [](int write_fd) {
      struct pollfd p = {write_fd, 0, 0};
      return poll(&p, 1, 0) >= 0 && (p.revents & POLLERR) != 0;
    };
    CHECK(g_fake.created_read_fds.size() == 10);
    // Oldest two pipe read ends must have been closed on eviction.
    for (size_t i = 0; i < 2; ++i) {
      CHECK(read_end_closed(g_fake.created_write_fds[i]));
    }
    // Newest eight pipe read ends remain open while tracker lives.
    for (size_t i = 2; i < 10; ++i) {
      CHECK(!read_end_closed(g_fake.created_write_fds[i]));
    }
  }
  // Destructor closes all remaining cached pipe read ends.
  for (size_t i = 2; i < 10; ++i) {
    struct pollfd p = {g_fake.created_write_fds[i], 0, 0};
    CHECK(poll(&p, 1, 0) >= 0 && (p.revents & POLLERR) != 0);
  }
  g_fake.cleanup_writes();
}

}  // namespace

int main() {
  test_parse_schedstat();
  test_note_swap_deltas_and_banks();
  test_lru_fd_eviction_and_dtor();
  if (g_failures != 0) {
    fprintf(stderr, "swapschedtest: %d failure(s)\n", g_failures);
    return 1;
  }
  puts("ok: 0 failure(s)");
  return 0;
}
