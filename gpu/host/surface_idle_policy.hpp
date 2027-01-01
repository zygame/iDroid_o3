// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

#include <algorithm>
#include <chrono>
#include <cstddef>
#include <cstdint>
#include <limits>

namespace idroid::surface_idle {

struct Config {
  size_t presented_blocks = 6;
  uint64_t presented_bytes_floor = 80ull << 20;
  uint64_t presented_bytes_ceiling = 192ull << 20;
  uint64_t presented_bytes_tight_ceiling = 96ull << 20;
  std::chrono::milliseconds presented_ttl{15000};
  std::chrono::milliseconds presented_ttl_tight{3000};

  size_t other_blocks = 4;
  uint64_t other_bytes_floor = 56ull << 20;
  uint64_t other_bytes_ceiling = 128ull << 20;
  std::chrono::milliseconds other_ttl{250};
  std::chrono::milliseconds other_ttl_tight{50};
};

struct EffectiveLimits {
  size_t presented_blocks = 0;
  uint64_t presented_bytes = 0;
  std::chrono::milliseconds presented_ttl{0};

  size_t other_blocks = 0;
  uint64_t other_bytes = 0;
  std::chrono::milliseconds other_ttl{0};
};

constexpr std::chrono::milliseconds presented_ttl(const Config& cfg, bool tight) {
  return tight ? cfg.presented_ttl_tight : cfg.presented_ttl;
}

constexpr std::chrono::milliseconds other_ttl(const Config& cfg, bool tight) {
  return tight ? cfg.other_ttl_tight : cfg.other_ttl;
}

constexpr uint64_t saturating_mul(size_t count, uint64_t bytes) {
  constexpr uint64_t kMax = std::numeric_limits<uint64_t>::max();
  if (count == 0 || bytes == 0) return 0;
  if (bytes > kMax / static_cast<uint64_t>(count)) return kMax;
  return static_cast<uint64_t>(count) * bytes;
}

constexpr EffectiveLimits compute_limits(const Config& cfg,
                                         size_t req_presented_blocks,
                                         uint64_t req_presented_bytes,
                                         uint64_t max_presented_surface_bytes,
                                         uint64_t max_other_surface_bytes,
                                         bool tight) {
  EffectiveLimits limits{};
  limits.presented_ttl = presented_ttl(cfg, tight);
  limits.other_ttl = other_ttl(cfg, tight);
  if (req_presented_blocks == 0 || req_presented_bytes == 0) {
    return limits;
  }

  limits.presented_blocks = req_presented_blocks;
  if (!tight) {
    const uint64_t ceiling = std::max(req_presented_bytes, cfg.presented_bytes_ceiling);
    const uint64_t desired = saturating_mul(req_presented_blocks, max_presented_surface_bytes);
    limits.presented_bytes = std::max(req_presented_bytes, std::min(ceiling, desired));
  } else {
    const uint64_t ceiling = std::max(req_presented_bytes, cfg.presented_bytes_tight_ceiling);
    const size_t min_swapchain = std::min<size_t>(req_presented_blocks, 3);
    const uint64_t desired = saturating_mul(min_swapchain, max_presented_surface_bytes);
    limits.presented_bytes = std::max(req_presented_bytes, std::min(ceiling, desired));
  }

  limits.other_blocks = cfg.other_blocks;
  const uint64_t other_ceiling = std::max(cfg.other_bytes_floor, cfg.other_bytes_ceiling);
  const uint64_t other_desired = saturating_mul(cfg.other_blocks, max_other_surface_bytes);
  limits.other_bytes = std::max(cfg.other_bytes_floor, std::min(other_ceiling, other_desired));
  return limits;
}

}  // namespace idroid::surface_idle
