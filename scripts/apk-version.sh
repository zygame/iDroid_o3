# SPDX-License-Identifier: GPL-3.0-or-later
# Sourced by build-apk.sh. An O3 build between releases keeps its base code
# so that installing the next release never requires a version downgrade.
if [ -z "${VERSION_NAME:-}" ] || [ -z "${VERSION_CODE:-}" ]; then
  # Prefer the fork's own o3-* tag: after upstream history is merged, upstream v* tags can be
  # closer and would otherwise make the version look like an upstream release.
  description=$(git describe --tags --match 'o3-[0-9]*' --dirty 2>/dev/null) || description=
  case "$description" in
    o3-*)
      number=${description#o3-}
      number=${number%%-*}
      case "$number" in
        ''|0*|*[!0-9]*) echo "Invalid O3 version: $description" >&2; exit 1 ;;
      esac
      o3_base=0.12.0
      if [ "$number" -ge 1538 ]; then o3_base=0.15.2; elif [ "$number" -ge 1535 ]; then o3_base=0.13.0; fi
      : "${VERSION_NAME:=$o3_base-$number-o3${description#o3-$number}}"
      : "${VERSION_CODE:=$number}"
      ;;
    *)
      description=$(git describe --tags --match 'v[0-9]*' --dirty 2>/dev/null) || description=
      case "$description" in
        v*) : "${VERSION_NAME:=${description#v}}" ;;
      esac
      ;;
  esac
fi
if [ -z "${VERSION_NAME:-}" ]; then
  VERSION_NAME=0.0-unknown
  echo "build-apk.sh: no git tag: version $VERSION_NAME"
fi
if [ -z "${VERSION_CODE:-}" ]; then
  VERSION_CODE="$(git rev-list --count HEAD 2>/dev/null)" || VERSION_CODE=
  [ -n "$VERSION_CODE" ] || { VERSION_CODE=1; echo "build-apk.sh: no git history: version code 1"; }
fi
