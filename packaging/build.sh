#!/bin/bash
set -euo pipefail
version=$(plutil -extract CFBundleShortVersionString raw cmd/desktop/Info.plist)
[[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
[[ ${RELEASE_TAG:-v$version} == "v$version" ]] || { echo 'Tag differs from Info.plist'; exit 1; }
platform=$1
export GOARCH=$2
case "$GOARCH" in
  amd64) cpu=x86_64 ;;
  arm64) cpu=arm64 ;;
  *) exit 1 ;;
esac
out="bin/release/$version"
mkdir -p "$out"
work=$(mktemp -d "$PWD/bin/stage.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
base="OCI-Watch-$version-$platform-$GOARCH"
flags=(-mod=readonly -trimpath -buildvcs=false -tags desktop,production)
case "$platform" in
windows)
  file="$base.exe"
  GOOS=windows CGO_ENABLED=0 go build "${flags[@]}" -ldflags '-H windowsgui -s -w' -o "$work/$file" ./cmd/desktop
  python3 packaging/verify.py "$work/$file"
  python3 packaging/audit.py "$work/$file"
  ;;
macos)
  file="$base.dmg"
  export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1 GOOS=darwin
  app="$work/image/OCI Watch.app"
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  cp cmd/desktop/Info.plist "$app/Contents/"
  cp bin/Watch.icns "$app/Contents/Resources/"
  binary="$app/Contents/MacOS/oci-watch-desktop"
  go build "${flags[@]}" -ldflags '-s -w -extldflags=-mmacosx-version-min=13.0' -o "$binary" ./cmd/desktop
  lipo "$binary" -verify_arch "$cpu"
  codesign --force --sign - "$app"
  codesign --verify --strict "$app"
  python3 packaging/audit.py "$binary"
  ln -s /Applications "$work/image/Applications"
  hdiutil makehybrid -hfs -hfs-volume-name "OCI Watch $version" -o "$work/raw.dmg" "$work/image"
  hdiutil convert "$work/raw.dmg" -format UDZO -o "$work/$file"
  hdiutil verify "$work/$file"
  if [[ -e "$out/OCI Watch.app" ]]; then mv "$out/OCI Watch.app" "$work/previous.app"; fi
  mv "$app" "$out/"
  ;;
*) exit 1 ;;
esac
mv "$work/$file" "$out/"
