# SPDX-License-Identifier: GPL-3.0-or-later
"""Inject cancellation during preadv vector copy and fault recovery, without racing a timer."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]


@unittest.skipUnless(sys.platform.startswith("linux") and sys.maxsize > 2**32, "Linux LP64 syscall ABI")
class PreadvCancel(unittest.TestCase):
    def test_cancel_before_each_host_attempt(self):
        bsd = (ROOT / "kernel/bsd.cpp").read_text()
        start = bsd.index("case B_preadv:")
        dispatch = bsd[start:bsd.index("case B_pwritev:", start)]
        start = bsd.index("static int copy_guest_iovecs(")
        copy = bsd[start:bsd.index("\n}", start) + 2]
        harness = r"""
#include <cassert>
#include <cstdio>
#include <cstring>
#include <sys/syscall.h>
#include <sys/uio.h>
#include <unistd.h>
#include "kernel/pthread_cancel.h"
namespace pthread_cancel = idroid::pthread_cancel;
namespace d { constexpr int EFAULT_ = EFAULT, EINVAL_ = EINVAL; }
struct Sys { static long fail(int err) { return -err; } };
long host(long n) { return n < 0 ? -errno : n; }
long transfer(int, bool, long result) { return result; }
void prepare_file_read(int, const iovec*, int, const off_t*) {}

uint32_t flags;
enum Phase { None, Copy, Recover } cancel_at;
bool fault;
int attempts;
void mark() {
  assert(pthread_cancel::mark_cancel(&flags));
  pthread_cancel::finish_cancel_wake(&flags);
}
bool copy_in(void* dst, uint64_t src, size_t len) {
  memcpy(dst, reinterpret_cast<void*>(src), len);
  if (cancel_at == Copy) mark();
  return true;
}
namespace vm { bool range_in_guest(uint64_t, size_t) { return true; } }
namespace memobj {
bool prepare_write(uint64_t, size_t) {
  if (cancel_at == Recover) {
    mark();
    cancel_at = None;
  }
  return true;
}
}
// Model entry.S's last flag check and Linux's raw -errno return convention.
long invoke(const uint32_t* f, long nr, long fd, long vec, long count, long pos, long hi, long) {
  assert(nr == SYS_preadv && f == &flags);
  ++attempts;
  if (pthread_cancel::should_cancel_active(f)) return -EINTR;
  if (fault && attempts == 1) return -EFAULT;
  long r = syscall(nr, fd, vec, count, pos, hi);
  return r < 0 ? -errno : r;
}
""" + copy + r"""
enum Call { B_preadv, B_preadv_nocancel };
long dispatch(Call n, const uint64_t* a) {
  switch (n) {
""" + dispatch + r"""
  }
  return -ENOSYS;
}
int main() {
  FILE* file = tmpfile();
  assert(file);
  int fd = fileno(file);
  assert(write(fd, "abc", 3) == 3);
  char buf[2] = {};
  iovec vec[1024] = {{buf, 1}, {buf + 1, 1}};
  uint64_t a[] = {uint64_t(fd), reinterpret_cast<uint64_t>(vec), 1024, 1};
  pthread_cancel::g_cancel_syscall = invoke;
  auto run = [&](Phase phase, bool inject_fault) {
    cancel_at = phase;
    fault = inject_fault;
    attempts = 0;
    flags = pthread_cancel::kInitialFlags;
    pthread_cancel::CancelPointGuard guard(&flags);
    assert(!guard.should_cancel_now());
    return dispatch(B_preadv, a);
  };
  assert(run(Copy, false) == -EINTR && attempts == 1 && !buf[0]);
  a[2] = 2;
  assert(run(Recover, true) == -EINTR && attempts == 2 && !buf[0]);
  assert(run(None, true) == 2 && attempts == 2 && !memcmp(buf, "bc", 2));
  a[3] += 1ULL << 32;
  assert(run(None, false) == 0 && attempts == 1);  // truncation would read "bc"
  a[3] = uint64_t(-1);
  assert(run(None, false) == -EINVAL);
  assert(lseek(fd, 0, SEEK_CUR) == 3);
  a[3] = 0;
  attempts = 0;
  assert(dispatch(B_preadv_nocancel, a) == 2 && !attempts && !memcmp(buf, "ab", 2));
  fclose(file);
}
"""
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / "preadv_cancel"
            subprocess.run([os.environ.get("CXX", "c++"), "-std=c++20", "-O2", "-I", ROOT,
                            "-x", "c++", "-", "-o", binary], input=harness, text=True, check=True)
            subprocess.run([binary], cwd=tmp, check=True, timeout=10)


if __name__ == "__main__":
    unittest.main()
