// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

#include <string_view>

namespace idroid::duo_camera {

// 24B91034 ships the usual ISP path in its dyld shared cache. Loading
// iDroid's own provider first under a distinct path gives the subsequent
// standard lookup the provider's existing install name. No cache changes.
inline constexpr char kDaemon[] = "/usr/libexec/cameracaptured";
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

inline bool provider_path(std::string_view path) {
  return path.ends_with("/System/Library/MediaCapture/ISP.mediacapture") || path.ends_with(kProvider);
}

}  // namespace idroid::duo_camera
