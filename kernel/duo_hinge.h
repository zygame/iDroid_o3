// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

#include <algorithm>
#include <cmath>
#include <cstdint>

namespace idroid::duo {

constexpr double kHingeClosedBelow = 30.0;
constexpr double kHingeOpenFlatAt = 175.0;
constexpr uint64_t kHingeMinDtNs = 1'000'000ull;
constexpr uint64_t kHingeMaxDtNs = 500'000'000ull;
constexpr uint64_t kHingeVelocityStaleNs = 200'000'000ull;
constexpr double kHingeMaxVelocityDegPerSec = 500.0;

inline uint8_t hinge_device_state(double degrees, int screen) {
  if (screen == 1) return 1;
  if (degrees >= kHingeOpenFlatAt) return 3;
  if (screen == 2 || degrees >= kHingeClosedBelow) return 2;
  return 1;
}

inline double hinge_velocity(double degrees, uint64_t time_ns, double last_degrees, uint64_t last_ns) {
  if (!std::isfinite(degrees) || !std::isfinite(last_degrees)) return 0.0;
  if (degrees <= 0.0 || degrees >= 180.0) return 0.0;
  if (!last_ns || time_ns <= last_ns) return 0.0;
  const uint64_t dt_ns = time_ns - last_ns;
  if (dt_ns < kHingeMinDtNs || dt_ns > kHingeMaxDtNs) return 0.0;
  const double delta = degrees - last_degrees;
  if (delta == 0.0) return 0.0;
  return std::clamp(delta * 1e9 / static_cast<double>(dt_ns), -kHingeMaxVelocityDegPerSec,
                    kHingeMaxVelocityDegPerSec);
}

inline bool hinge_velocity_stale(uint64_t now_ns, uint64_t updated_ns) {
  if (!updated_ns || now_ns < updated_ns) return true;
  return now_ns - updated_ns >= kHingeVelocityStaleNs;
}

}  // namespace idroid::duo
