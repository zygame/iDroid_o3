// SPDX-License-Identifier: GPL-3.0-or-later

#include <chrono>
#include <cstdint>
#include <cstdio>
#include <limits>

#include "gpu/host/surface_idle_policy.hpp"

namespace {

int g_failures = 0;

void check(bool cond, const char* msg) {
  if (!cond) {
    std::fprintf(stderr, "FAIL: %s\n", msg);
    ++g_failures;
  }
}

}  // namespace

int main() {
  using namespace idroid::surface_idle;
  constexpr Config cfg{};
  constexpr uint64_t kMiB = 1ull << 20;
  constexpr uint64_t kDuoPresented = 28852224ull;  // 2007x2853 XR10_sRGB (~27.52 MiB)
  constexpr uint64_t kDuoOther = 23134208ull;      // 2853x2007 (~22.06 MiB)
  constexpr uint64_t kIphone14 = 12058624ull;      // ~11.5 MiB

  // Full eviction zeroes all block and byte limits while preserving TTL queries.
  {
    const auto normal = compute_limits(cfg, 0, 0, kDuoPresented, kDuoOther, false);
    check(normal.presented_blocks == 0 && normal.presented_bytes == 0, "full evict presented == 0");
    check(normal.other_blocks == 0 && normal.other_bytes == 0, "full evict other == 0");
    check(normal.presented_ttl == std::chrono::milliseconds(15000), "normal presented TTL");
    check(normal.other_ttl == std::chrono::milliseconds(250), "normal other TTL");

    const auto tight = compute_limits(cfg, 6, 0, kDuoPresented, kDuoOther, true);
    check(tight.presented_blocks == 0 && tight.presented_bytes == 0, "zero bytes full evict");
    check(tight.other_blocks == 0 && tight.other_bytes == 0, "zero bytes full evict other");
    check(tight.presented_ttl == std::chrono::milliseconds(3000), "tight presented TTL");
    check(tight.other_ttl == std::chrono::milliseconds(50), "tight other TTL");
  }

  // Standard resolution keeps the 80 MiB presented and 56 MiB other floors.
  {
    const auto normal = compute_limits(cfg, 6, 80 * kMiB, kIphone14, kIphone14, false);
    check(normal.presented_blocks == 6, "iphone14 normal presented blocks");
    check(normal.presented_bytes == 80 * kMiB, "iphone14 normal presented floor");
    check(normal.other_blocks == 4, "iphone14 normal other blocks");
    check(normal.other_bytes == 56 * kMiB, "iphone14 normal other floor");
    check(normal.presented_ttl == std::chrono::milliseconds(15000), "iphone14 normal pres ttl");
    check(normal.other_ttl == std::chrono::milliseconds(250), "iphone14 normal other ttl");

    const auto tight = compute_limits(cfg, 6, 80 * kMiB, kIphone14, kIphone14, true);
    check(tight.presented_blocks == 6, "iphone14 tight presented blocks");
    check(tight.presented_bytes == 80 * kMiB, "iphone14 tight presented floor");
    check(tight.other_blocks == 4, "iphone14 tight other blocks");
    check(tight.other_bytes == 56 * kMiB, "iphone14 tight other floor");
    check(tight.presented_ttl == std::chrono::milliseconds(3000), "iphone14 tight pres ttl");
    check(tight.other_ttl == std::chrono::milliseconds(50), "iphone14 tight other ttl");
  }

  // High-res inner display scales proportionally to avoid swapchain thrash.
  {
    const auto normal = compute_limits(cfg, 6, 80 * kMiB, kDuoPresented, kDuoOther, false);
    check(normal.presented_blocks == 6, "duo normal presented blocks");
    check(normal.presented_bytes == 6 * kDuoPresented, "duo normal presented bytes == 6 * 28852224");
    check(normal.other_blocks == 4, "duo normal other blocks");
    check(normal.other_bytes == 4 * kDuoOther, "duo normal other bytes == 4 * 23134208");
    check(normal.presented_ttl == std::chrono::milliseconds(15000), "duo normal pres ttl");
    check(normal.other_ttl == std::chrono::milliseconds(250), "duo normal other ttl");

    const auto tight = compute_limits(cfg, 6, 80 * kMiB, kDuoPresented, kDuoOther, true);
    check(tight.presented_blocks == 6, "duo tight presented blocks");
    check(tight.presented_bytes == 3 * kDuoPresented, "duo tight presented bytes == 3 * 28852224");
    check(tight.presented_bytes <= 96 * kMiB, "duo tight presented bytes <= 96 MiB");
    check(tight.other_blocks == 4, "duo tight other blocks");
    check(tight.other_bytes == 4 * kDuoOther, "duo tight other bytes before trim halving");
    check(tight.presented_ttl == std::chrono::milliseconds(3000), "duo tight pres ttl");
    check(tight.other_ttl == std::chrono::milliseconds(50), "duo tight other ttl");
  }

  // Oversized surfaces clamp cleanly to ceilings without overflow.
  {
    constexpr uint64_t kMax = std::numeric_limits<uint64_t>::max();
    const auto big_normal = compute_limits(cfg, 6, 80 * kMiB, 100 * kMiB, 100 * kMiB, false);
    check(big_normal.presented_bytes == 192 * kMiB, "100 MiB normal presented ceiling");
    check(big_normal.other_bytes == 128 * kMiB, "100 MiB normal other ceiling");

    const auto big_tight = compute_limits(cfg, 6, 80 * kMiB, 100 * kMiB, 100 * kMiB, true);
    check(big_tight.presented_bytes == 96 * kMiB, "100 MiB tight presented ceiling");
    check(big_tight.other_bytes == 128 * kMiB, "100 MiB tight other ceiling");

    const auto ovf_normal = compute_limits(cfg, 6, 80 * kMiB, kMax, kMax, false);
    check(ovf_normal.presented_bytes == 192 * kMiB, "UINT64_MAX normal presented ceiling");
    check(ovf_normal.other_bytes == 128 * kMiB, "UINT64_MAX normal other ceiling");

    const auto ovf_tight = compute_limits(cfg, 6, 80 * kMiB, kMax, kMax, true);
    check(ovf_tight.presented_bytes == 96 * kMiB, "UINT64_MAX tight presented ceiling");
    check(ovf_tight.other_bytes == 128 * kMiB, "UINT64_MAX tight other ceiling");
  }

  if (g_failures == 0) {
    std::printf("ok: 0 failure(s)\n");
    return 0;
  }
  std::fprintf(stderr, "FAILED: %d failure(s)\n", g_failures);
  return 1;
}
