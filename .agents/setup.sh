#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_VER="1.26.12"
GO_SHA256="625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f"
ANDROID_HOME="${ANDROID_HOME:-/opt/android-sdk}"
NDK_VERSION="29.0.14206865"
ANDROID_NDK="${ANDROID_NDK:-$ANDROID_HOME/ndk/$NDK_VERSION}"
SDK_PLATFORM="platforms;android-37.0"
SDK_BUILD_TOOLS="build-tools;37.0.0"

# Persist PATH and Android env exports idempotently for non-interactive shells.
touch "$HOME/.bashrc"
sed -i '/case \$- in/,/esac/d' "$HOME/.bashrc" 2>/dev/null || true
for line in \
  'export PATH="$HOME/.local/go/bin:$HOME/.local/bin:$PATH"' \
  "export ANDROID_HOME=\"$ANDROID_HOME\"" \
  "export ANDROID_NDK=\"$ANDROID_NDK\""; do
  grep -qxF "$line" "$HOME/.bashrc" || echo "$line" >> "$HOME/.bashrc"
done
export PATH="$HOME/.local/go/bin:$HOME/.local/bin:$PATH"
export ANDROID_HOME
export ANDROID_NDK

# Ensure required apt packages are installed.
if command -v apt-get >/dev/null 2>&1 && command -v dpkg-query >/dev/null 2>&1; then
  APT_PACKAGES=(
    cmake
    ninja-build
    patch
    zlib1g-dev
    zip
    unzip
    pkg-config
    bison
    flex
    glslang-tools
    spirv-tools
  )
  MISSING_APT=()
  for pkg in "${APT_PACKAGES[@]}"; do
    status="$(dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null || true)"
    if [ "$status" != "install ok installed" ]; then
      MISSING_APT+=("$pkg")
    fi
  done
  if [ "${#MISSING_APT[@]}" -gt 0 ]; then
    if [ "$(id -u)" -ne 0 ]; then
      sudo DEBIAN_FRONTEND=noninteractive apt-get update -qq
      sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${MISSING_APT[@]}"
    else
      DEBIAN_FRONTEND=noninteractive apt-get update -qq
      DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${MISSING_APT[@]}"
    fi
  fi
fi

# Ensure Go >= 1.26 (tools/fwprep/go.mod requires go 1.26.0).
go_ok=0
if command -v go >/dev/null 2>&1; then
  go_raw="$(go version | awk '{print $3}')"
  if [[ "$go_raw" =~ ^go([0-9]+)\.([0-9]+) ]]; then
    go_maj="${BASH_REMATCH[1]}"
    go_min="${BASH_REMATCH[2]}"
    if [ "$go_maj" -gt 1 ] || { [ "$go_maj" -eq 1 ] && [ "$go_min" -ge 26 ]; }; then
      go_ok=1
    fi
  fi
fi
if [ "$go_ok" -eq 0 ]; then
  if [ "$(uname -s)" != "Linux" ] || [ "$(uname -m)" != "x86_64" ]; then
    echo "setup.sh: Go >= 1.26 is required (found: $(command -v go >/dev/null 2>&1 && go version || echo missing))" >&2
    exit 1
  fi
  mkdir -p "$HOME/.local"
  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "$tmp_dir"' EXIT
  curl -fsSL "https://go.dev/dl/go${GO_VER}.linux-amd64.tar.gz" -o "$tmp_dir/go.tar.gz"
  echo "${GO_SHA256}  $tmp_dir/go.tar.gz" | sha256sum -c -
  rm -rf "$HOME/.local/go"
  tar -C "$HOME/.local" -xzf "$tmp_dir/go.tar.gz"
  rm -rf "$tmp_dir"
  trap - EXIT
fi

# Ensure Android NDK 29, Platform 37.0, and Build-Tools 37.0.0 are installed.
MISSING_SDK=()
[ -d "$ANDROID_NDK" ] || MISSING_SDK+=("ndk;$NDK_VERSION")
[ -f "$ANDROID_HOME/platforms/android-37.0/android.jar" ] || MISSING_SDK+=("$SDK_PLATFORM")
[ -d "$ANDROID_HOME/build-tools/37.0.0" ] || MISSING_SDK+=("$SDK_BUILD_TOOLS")
if [ "${#MISSING_SDK[@]}" -gt 0 ]; then
  SDKMANAGER="$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager"
  if [ ! -x "$SDKMANAGER" ]; then
    echo "setup.sh: sdkmanager not found at $SDKMANAGER" >&2
    exit 1
  fi
  (set +o pipefail; yes | "$SDKMANAGER" --sdk_root="$ANDROID_HOME" "${MISSING_SDK[@]}" >/dev/null)
  test -d "$ANDROID_NDK"
  test -f "$ANDROID_HOME/platforms/android-37.0/android.jar"
  test -d "$ANDROID_HOME/build-tools/37.0.0"
fi

# Ensure Python dependencies for fw/isa_census.py and Mesa/driver tooling.
if ! command -v meson >/dev/null 2>&1 || ! python3 -c "import numpy, mako, packaging, yaml" >/dev/null 2>&1; then
  python3 -m pip install --no-input -q numpy meson mako packaging pyyaml
  if command -v pyenv >/dev/null 2>&1; then
    pyenv rehash
  fi
fi

# Pre-download tools/fwprep Go modules when present.
if [ -f "$REPO_ROOT/tools/fwprep/go.mod" ]; then
  (cd "$REPO_ROOT/tools/fwprep" && go mod download)
fi
