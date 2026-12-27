// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

#include <algorithm>
#include <cstring>
#include <fcntl.h>
#include <string_view>
#include <sys/stat.h>
#include <unistd.h>

namespace idroid::duo_camera {

// 24B91034 ships the usual ISP path in its dyld shared cache. Loading
// iDroid's own provider first under a distinct path gives the subsequent
// standard lookup the provider's existing install name. No cache changes.
inline constexpr char kDaemon[] = "/usr/libexec/cameracaptured";
inline constexpr char kStandard[] = "/System/Library/MediaCapture/ISP.mediacapture";
inline constexpr char kProvider[] = "/usr/libexec/idroid-camera/ISP.mediacapture";
inline constexpr char kEnvironment[] = "DYLD_INSERT_LIBRARIES=/usr/libexec/idroid-camera/ISP.mediacapture";
static_assert(std::string_view(kEnvironment).substr(sizeof("DYLD_INSERT_LIBRARIES=") - 1) == kProvider);

inline bool eligible(std::string_view program, std::string_view machine, std::string_view build,
                     bool camera_gpu, const char* const* vars, int count) {
  if (!camera_gpu || program != kDaemon || machine != "iPhone19,4" || build != "24B91034") return false;
  for (int i = 0; i < count; ++i)
    if (std::string_view(vars[i]).starts_with("DYLD_INSERT_LIBRARIES=")) return false;
  return true;
}

// The panel reports the current boot's result. Standalone kernel runs
// have no panel result, but still require byte-identical regular files.
// This runs once at capture daemon launch, never in the frame path.
inline bool prepared(const char* result, const char* standard, const char* alternate) {
  if (result && std::string_view(result) != "1") return false;
  constexpr int flags = O_RDONLY | O_CLOEXEC | O_NOFOLLOW | O_NONBLOCK;
  const int a = open(standard, flags);
  if (a < 0) return false;
  const int b = open(alternate, flags);
  struct stat sa, sb;
  bool same = b >= 0 && fstat(a, &sa) == 0 && fstat(b, &sb) == 0 &&
              S_ISREG(sa.st_mode) && S_ISREG(sb.st_mode) && sa.st_size > 0 && sa.st_size == sb.st_size;
  char left[4096], right[4096];
  for (off_t at = 0; same && at < sa.st_size;) {
    const ssize_t n = std::min<off_t>(sizeof(left), sa.st_size - at);
    same = pread(a, left, n, at) == n && pread(b, right, n, at) == n && !std::memcmp(left, right, n);
    at += n;
  }
  if (b >= 0) close(b);
  close(a);
  return same;
}

inline bool provider_path(std::string_view path) {
  return path.ends_with(kStandard) || path.ends_with(kProvider);
}

}  // namespace idroid::duo_camera
