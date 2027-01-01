# SPDX-License-Identifier: GPL-3.0-or-later
# Sourced by build-apk.sh. This branch tracks upstream tiann/iDroid v0.15.2:
# the visible version matches upstream; the code keeps counting commits.
if [ -z "${VERSION_NAME:-}" ]; then
  VERSION_NAME=0.15.2
fi
if [ -z "${VERSION_CODE:-}" ]; then
  VERSION_CODE="$(git rev-list --count HEAD 2>/dev/null)" || VERSION_CODE=
  [ -n "$VERSION_CODE" ] || { VERSION_CODE=1; echo "build-apk.sh: no git history: version code 1"; }
fi
