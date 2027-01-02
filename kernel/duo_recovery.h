// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

#include <cstdint>
#include <string_view>

namespace idroid::duo {
// Keep only the V68 startup control that reached the profile loader on 1515.
// A fabricated zero for the subsequent hardware queries stalled before V68.
inline bool camera_probe(std::string_view machine, std::string_view build,
                         std::string_view cls, std::string_view name, bool packaged,
                         unsigned type, unsigned selector, bool async, unsigned inputs,
                         bool struct_io, unsigned outputs) {
  return machine == "iPhone19,4" && build == "24B91034" &&
         cls == "AppleCamera" && name == "iDroidCamera" && !packaged &&
         type == 42 && selector == 3 && !async && inputs == 1 && !struct_io && outputs == 0;
}

// Called only on real finger downs. Retry the empty wake message once per
// stalled reader position, without touching queue contents or replaying input.
struct TouchWake {
  uint32_t port = 0, head = 0;
  uint64_t since = 0;
  bool retried = false;

  bool retry(uint64_t now, uint32_t receiver, uint32_t read, uint32_t write) {
    if (!receiver || read == write) {
      *this = {};
      return false;
    }
    if (receiver != port || read != head || now < since) {
      *this = {receiver, read, now, false};
      return false;
    }
    if (retried || now - since < 1200) return false;
    retried = true;
    return true;
  }
};
}  // namespace idroid::duo
