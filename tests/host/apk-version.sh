#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
set -eu
version_script=$PWD/scripts/apk-version.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q
git config user.name "APK test"
git config user.email "apk@example.invalid"
unset VERSION_NAME VERSION_CODE
version() (
  . "$version_script"
  echo "$VERSION_NAME ($VERSION_CODE)"
)
git commit -qs --allow-empty -m base
git tag v0.12.0
test "$(version)" = "0.12.0 (1)"
git commit -qs --allow-empty -m fork
git tag -a o3-1525 -m O3
test "$(version)" = "0.12.0-1525-o3 (1525)"
git commit -qs --allow-empty -m next
test "$(version)" = "0.12.0-1525-o3-1-g$(git rev-parse --short HEAD) (1525)"
git commit -qs --allow-empty -m irisin
git tag -a o3-1535 -m O3
test "$(version)" = "0.13.0-1535-o3 (1535)"
git commit -qs --allow-empty -m next
test "$(version)" = "0.13.0-1535-o3-1-g$(git rev-parse --short HEAD) (1535)"
git commit -qs --allow-empty -m v0152
git tag -a o3-1538 -m O3
test "$(version)" = "0.15.2-1538-o3 (1538)"
git commit -qs --allow-empty -m next
test "$(version)" = "0.15.2-1538-o3-1-g$(git rev-parse --short HEAD) (1538)"
test "$(VERSION_NAME=custom VERSION_CODE=42 version)" = "custom (42)"
