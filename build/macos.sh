#!/bin/bash
# Run on a Mac with Xcode Command Line Tools, Go and Node.js.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ "$(uname -s)" == Darwin ]] || { echo 'macOS is required.' >&2; exit 1; }
export CGO_ENABLED=1 GOOS=darwin MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_CFLAGS="-O2 -g0 -mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"
export CGO_LDFLAGS="-mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"
version=$(node -p 'require("./frontend/package.json").version')
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 1
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
app="$work/volume/Agent Wrapped.app"
res="$app/Contents/Resources"
bin="$app/Contents/MacOS/AgentWrapped"
icons="$work/AppIcon.iconset"
mkdir -p "$res" "$(dirname "$bin")" "$icons" dist
npm --prefix frontend ci --no-audit --no-fund
npm --prefix frontend test
npm --prefix frontend run build
go mod download
go mod verify
go test -count=1 ./...
go vet ./...
for arch in arm64 amd64; do
  echo "Compiling darwin/$arch"
  GOARCH="$arch" go build -trimpath -buildvcs=false -tags desktop,production \
    -ldflags='-s -w' -o "$work/$arch" .
done
lipo -create "$work/arm64" "$work/amd64" -output "$bin"
lipo "$bin" -verify_arch arm64 x86_64
chmod 755 "$bin"
sed "s/@VERSION@/$version/g" build/macos/Info.plist > "$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"
for size in 16 32 128 256 512; do
  sips -z "$size" "$size" build/macos/AppIcon.png --out "$icons/icon_${size}x${size}.png" >/dev/null
  sips -z "$((size*2))" "$((size*2))" build/macos/AppIcon.png --out "$icons/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$res/AppIcon.icns"
cp LICENSE "$res/"
node build/notices.mjs "$res/THIRD_PARTY_NOTICES.txt"
# Ad-hoc signature for local integrity only. This is not Developer ID signing.
codesign --force --sign - --timestamp=none "$app"
codesign --verify --strict --all-architectures --verbose=2 "$app"
ln -s /Applications "$work/volume/Applications"
output="dist/Agent-Wrapped-$version-macOS-Universal.dmg"
hdiutil create -ov -fs HFS+ -volname 'Agent Wrapped' -format UDZO -srcfolder "$work/volume" "$output"
hdiutil verify "$output"
shasum -a 256 "$output"
if [[ "$#" -gt 0 && "$1" == --self-test ]]; then
  bash build/macos/test.sh "$output"
fi
