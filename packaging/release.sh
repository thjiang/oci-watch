#!/bin/bash
set -euo pipefail
version=$(plutil -extract CFBundleShortVersionString raw cmd/desktop/Info.plist)
files=()
for arch in amd64 arm64; do
  bash packaging/build.sh windows "$arch"
  bash packaging/build.sh macos "$arch"
  files+=("OCI-Watch-$version-windows-$arch.exe" "OCI-Watch-$version-macos-$arch.dmg")
done
cp docs/installation.md "bin/release/$version/安装说明.md"
cd "bin/release/$version"
shasum -a 256 "${files[@]}" > SHA256SUMS
shasum -a 256 -c SHA256SUMS
