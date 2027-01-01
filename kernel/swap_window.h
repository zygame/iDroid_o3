// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

#include <cstdint>

namespace idroid {

// One per display, serialized by the swap queue lock. Only evented pictures
// receive tickets. Those cannot be coalesced and one worker retires them in
// FIFO order. A later producer must never extend an earlier producer's wait.
class SwapWindow {
 public:
  uint64_t issue() { return ++issued_; }
  void finish(uint64_t ticket) { finished_ = ticket; }
  bool full_through(uint64_t ticket) const {
    return ticket > finished_ && ticket - finished_ > 2;
  }

 private:
  uint64_t issued_ = 0, finished_ = 0;
};

}  // namespace idroid
