# SPDX-License-Identifier: GPL-3.0-or-later
"""Exercise the gpu-host allocator with delayed and out-of-order control replies."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SOURCE = (Path(__file__).resolve().parents[2] / 'gpu/host/gpu-host.cpp').read_text()


def methods(first, after):
    start = SOURCE.index(first)
    return SOURCE[start:SOURCE.index(after, start)]


HARNESS = r'''
#include "duo_cadence.h"
#include <algorithm>
#include <array>
#include <atomic>
#include <cassert>
#include <chrono>
#include <condition_variable>
#include <cstdint>
#include <cstdlib>
#include <map>
#include <mutex>
#include <optional>
#include <thread>
#include <vector>

struct Client {
  unsigned calls = 0;
  bool closed = false;
  bool is_backboard = false;
  unsigned context = 1;
  std::condition_variable wakes_changed;
};
struct RgfxBlockRelease { uint64_t offset, size; };
constexpr int RGFX_EVT_COMPLETE = 1, RGFX_STATUS_OK = 0;
struct Host {
  struct Waiter { bool done = false; };
  std::map<uint64_t, Waiter> waiters_;
  std::map<uint64_t, uint64_t> free_;
  std::mutex lock_, blocks_lock_, post_lock_;
  std::condition_variable blocks_changed_, returns_changed_;
  size_t returns_count_ = 0;
  uint64_t large_returns_bytes_ = 0;
  unsigned reclaiming_ = 0;
  uint64_t posted = 0, answered = 0, cleared = 0;
  bool surfaces_in_place_ = true;
  bool test_reply_now = false;
  int bytes_of(RgfxBlockRelease) { return 0; }
  uint64_t submit_control(int, int, bool, uint32_t, uint64_t* published_ns) {
    if (published_ns) *published_ns = cd_clock_ns();
    waiters_[++posted] = {};
    return posted;
  }
  template <typename Gone>
  void await_control(uint64_t seqno, std::vector<uint8_t>*, std::nullptr_t, Gone,
                     uint64_t* release_ack_ns) {
    if (!test_reply_now) std::this_thread::sleep_for(std::chrono::milliseconds(275));
    answered = seqno;
    if (release_ack_ns) *release_ack_ns = cd_clock_ns();
  }
  bool present_none(const char*, uint64_t) { return false; }
  void say(const char*, ...) { assert(false); }
  int status_of(const std::vector<uint8_t>&) { return RGFX_STATUS_OK; }
  void zero_block(uint64_t offset, uint64_t) {
    assert(answered == posted);
    cleared = offset;
  }
  std::vector<int> held_block_fds_;
  bool release_dma_buf_block(uint64_t, uint64_t, int) { return true; }
''' + methods('  struct BlockReturn {', '  void release_loop()') + r'''
  std::array<BlockReturn, kReturnSlots> returns_{};
  std::vector<PendingSurfaceBlock> pending_surface_blocks_;
''' + methods('  struct BlockDeadline', '  // Reclaim detached pages') + methods(
    '  void reclaim_block(', '  static bool in_blocks(') + r'''
};

constexpr uint64_t block = 4 << 20;

void delayed_coalescing() {
  Host h;
  Client c, other;
  h.free_[26 * block] = 15 * block;  // 100 MiB + [4 MiB pending | 60 MiB free]
  h.return_block(c, {25 * block, block}, false);
  assert(c.calls == 1 && !h.answered);
  assert(h.pending_fit(c, 1, 16 * block, 16384));
  assert(!h.pending_fit(other, 1, 16 * block, 16384));
  assert(!h.pending_fit(c, 0, 16 * block, 16384));  // a later release
  assert(!h.pending_fit(c, 1, 16 * block, 2 * block));  // wrong alignment
  Host::BlockDeadline expired{std::chrono::steady_clock::now(), 1};
  std::unique_lock<std::mutex> lock(h.blocks_lock_);
  assert(!h.wait_for_blocks(lock, expired, &other, 16 * block, 16384));
  std::thread device([&] {
    h.finish_return(h.returns_[0]);  // the mock answers after 275 ms
    std::lock_guard<std::mutex> blocks(h.blocks_lock_);
    std::lock_guard<std::mutex> hold(h.lock_);
    h.pop_return(0);
  });
  uint64_t offset = 0;
  Host::BlockDeadline deadline;
  while (!h.take_block(16 * block, 16384, &offset, &c, deadline.through))
    assert(h.wait_for_blocks(lock, deadline, &c, 16 * block, 16384));
  lock.unlock();
  device.join();
  assert(offset == 25 * block && h.cleared == offset && !c.calls);
}

void first_fit_order() {
  Host h;
  Client c, other;
  h.free_[26 * block] = 16 * block;
  h.return_block(c, {25 * block, block}, false);
  assert(c.calls == 1);
  uint64_t offset = 0;
  // A free span at 104 MiB fits either request, but taking its first 4 MiB
  // would leave two holes too small for the next 64 MiB request.
  assert(!h.take_block(block, 16384, &offset, &c));
  assert(h.free_.at(26 * block) == 16 * block);
  std::unique_lock<std::mutex> lock(h.blocks_lock_);
  std::thread device([&] {
    h.finish_return(h.returns_[0]);
    std::lock_guard<std::mutex> blocks(h.blocks_lock_);
    std::lock_guard<std::mutex> hold(h.lock_);
    h.pop_return(0);
  });
  Host::BlockDeadline deadline;
  while (!h.take_block(block, 16384, &offset, &c, deadline.through))
    assert(h.wait_for_blocks(lock, deadline, &c, block, 16384));
  assert(offset == 25 * block);
  deadline = {};
  while (!h.take_block(16 * block, 16384, &offset, &c, deadline.through))
    assert(h.wait_for_blocks(lock, deadline, &c, 16 * block, 16384));
  assert(offset == 26 * block);
  lock.unlock();
  device.join();

  // No wait for a better immediate fit, an aligned tie, or another owner.
  h.free_[block] = block;
  h.free_[26 * block] = 16 * block;
  h.return_block(c, {25 * block, block}, false);
  assert(h.take_block(block, 16384, &offset, &c) && offset == block);
  assert(h.take_block(block, 2 * block, &offset, &c) && offset == 26 * block);
  assert(h.take_block(block, 16384, &offset, &other) && offset == 27 * block);
}

void closing_client() {
  Host h;
  Client stream, closing;
  h.free_[64 * block] = 32 * block;
  auto enqueue = [&](Client& c, unsigned n) {
    h.return_block(c, {n * block, block}, false);
    h.waiters_.at(h.posted).done = true;
  };
  enqueue(stream, 1);
  enqueue(closing, 2);
  closing.closed = true;
  for (unsigned n = 3; n != 20; ++n) {
    const size_t ready = h.ready_return();
    enqueue(stream, n);  // new answer while the worker clears the selected block
    h.pop_return(ready);
    if (n >= 4) assert(!closing.calls);
  }
}

void o3_compositor_returns() {
  static CdPage page{};
  cd_page = &page;
  assert(setenv("O3_MEASURE", "1", 1) == 0);
  constexpr uint64_t mib = 1ull << 20;
  constexpr RgfxBlockRelease large{513 * mib, 64 * mib};
  constexpr RgfxBlockRelease later{577 * mib, 64 * mib};
  Client compositor;
  compositor.is_backboard = true;
  Host h;
  h.test_reply_now = true;
  h.free_[mib] = 256 * mib;
  h.return_block(compositor, large, false);
  h.return_block(compositor, later, false);
  assert(h.returns_count_ == 2 && h.large_returns_bytes_ == 128 * mib && compositor.calls == 2);
  assert(!h.answered && !h.cleared && h.ready_return() == 2);
  h.waiters_.at(2).done = true;
  assert(h.ready_return() == 1);
  h.finish_return(h.returns_[1], true);
  h.pop_return(1);
  assert(h.cleared == later.offset && h.large_returns_bytes_ == 64 * mib && compositor.calls == 1);
  h.return_block(compositor, {641 * mib, 64 * mib}, false);
  h.return_block(compositor, {705 * mib, 8 * mib}, false);
  assert(h.answered == 4 && h.cleared == 705 * mib && h.returns_count_ == 2);

  for (unsigned reason = 0; reason < 8; ++reason) {
    Host fallback;
    Client caller;
    fallback.test_reply_now = true;
    fallback.free_[mib] = (reason == 2 ? 64 : 256) * mib;
    fallback.surfaces_in_place_ = reason != 3;
    caller.is_backboard = reason != 1;
    caller.closed = reason == 6;
    page.tight = reason == 0;
    if (reason == 5) unsetenv("O3_MEASURE");
    fallback.return_block(caller, {large.offset, (reason == 7 ? 65 : 64) * mib}, reason == 4);
    assert(fallback.answered == 1 && fallback.cleared == large.offset && !fallback.returns_count_);
    assert(setenv("O3_MEASURE", "1", 1) == 0);
  }

  Host backlog;
  Client other;
  backlog.test_reply_now = true;
  backlog.free_[mib] = 256 * mib;
  for (size_t i = 0; i < Host::kRegularReturnSlots; ++i)
    backlog.return_block(other, {(513 + 4 * i) * mib, block}, false);
  assert(!backlog.answered);
  backlog.return_block(other, {545 * mib, block}, false);
  assert(backlog.answered == Host::kRegularReturnSlots + 1);
  for (size_t i = Host::kRegularReturnSlots; i < Host::kReturnSlots; ++i)
    backlog.return_block(compositor, {(549 + 4 * i) * mib, block}, false);
  assert(backlog.returns_count_ == Host::kReturnSlots && backlog.answered == Host::kRegularReturnSlots + 1);
  backlog.return_block(compositor, {589 * mib, block}, false);
  assert(backlog.answered == Host::kReturnSlots + 2);
  unsetenv("O3_MEASURE");
  cd_page = nullptr;
}

int main() {
  delayed_coalescing();
  first_fit_order();
  closing_client();
  o3_compositor_returns();
  Host h;
  Client c;
  h.free_[block] = block;
  uint64_t offset = 0;
  assert(h.take_block(block, block, &offset) && offset == block && h.free_.empty());

  // Full region. The only reusable range takes longer than the 200 ms
  // allowance for unrelated replies. An immediate same-size Alloc must work.
  h.return_block(c, {offset, block}, false);
  assert(!c.calls && h.answered == 1 && h.cleared == block);
  assert(h.take_block(block, block, &offset) && offset == block);

  // With ample spare space Free may return without a reply. An answer to
  // the second release makes that one reclaimable before the first.
  h.free_[16 * block] = 32 * block;
  uint64_t second = 0;
  assert(h.take_block(block, block, &second));
  h.return_block(c, {offset, block}, false);
  h.return_block(c, {second, block}, false);
  assert(c.calls == 2 && h.answered == 1 && h.ready_return() == 2);
  h.waiters_.at(3).done = true;
  assert(h.ready_return() == 1 && h.returns_[1].offset == second);
}
'''


class BlockReturnTest(unittest.TestCase):
    def test_pressure_and_out_of_order(self):
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp) / 'block-return'
            subprocess.run([os.environ.get('CXX', 'c++'), '-std=c++17', '-pthread',
                            '-I', str(Path(__file__).resolve().parents[2] / 'kernel'),
                            '-Wall', '-Wextra', '-Werror', '-x', 'c++', '-', '-o', output],
                           input=HARNESS, text=True, check=True)
            subprocess.run([output], timeout=5, check=True)


if __name__ == '__main__':
    unittest.main()
