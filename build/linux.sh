#!/usr/bin/env bash
# Linux x86-64, GTK 3 and WebKitGTK 4.1. No root privileges needed to build.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(uname -s) == Linux && $(uname -m) == x86_64 ]]
[[ $# == 0 || ( $# == 1 && $1 == --self-test ) ]] || { echo 'Usage: bash build/linux.sh [--self-test]'; exit 2; }
version=$(node -p "require('./frontend/package.json').version")
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
base=Agent-Wrapped-$version-Linux-x64
mkdir -p dist
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
root="$work/pkg"
share="$root/usr/share"
docs="$share/doc/agent-wrapped"
portable="$work/$base"
mkdir -p "$root/DEBIAN" "$root/usr/bin" "$docs" "$share/applications" "$share/pixmaps" "$portable"
export CGO_ENABLED=1
pkg-config --modversion gtk+-3.0 webkit2gtk-4.1
npm --prefix frontend ci --no-audit --no-fund
npm --prefix frontend test
npm --prefix frontend run build
go mod download
go mod verify
go test -tags webkit2_41 -count=1 ./...
go vet -tags webkit2_41 ./...
go build -buildvcs=false -trimpath -tags desktop,production,webkit2_41 -ldflags='-s -w' -o "$root/usr/bin/agent-wrapped" .
node build/notices.mjs "$docs/THIRD_PARTY_NOTICES.txt"
install -m644 LICENSE "$docs/copyright"
install -m644 build/macos/AppIcon.png "$share/pixmaps/agent-wrapped.png"
install -m644 build/agent-wrapped.desktop "$share/applications/agent-wrapped.desktop"
desktop-file-validate "$share/applications/agent-wrapped.desktop"
cat > "$root/DEBIAN/control" <<EOF
Package: agent-wrapped
Version: $version
Architecture: amd64
Section: utils
Priority: optional
Maintainer: Agent Wrapped contributors <contributors@agent-wrapped.invalid>
Depends: libc6 (>= 2.38), libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0
Recommends: fonts-noto-cjk
Homepage: https://github.com/litt1e-wha1e/Agent-Wrapped
Description: Local AI coding activity dashboard
 Track conversations and models from Codex, Antigravity and Claude Code
 with a private calendar, achievements and shareable reports.
EOF
dpkg-deb --root-owner-group --build "$root" "dist/$base.deb"
install -m755 "$root/usr/bin/agent-wrapped" "$portable/agent-wrapped"
install -m644 LICENSE "$docs/THIRD_PARTY_NOTICES.txt" "$portable/"
tar --owner=0 --group=0 --numeric-owner -C "$work" -czf "dist/$base.tar.gz" "$base"
dpkg-deb -x "dist/$base.deb" "$work/installed"
mkdir "$work/extracted"
tar -xzf "dist/$base.tar.gz" -C "$work/extracted"
app="$work/installed/usr/bin/agent-wrapped"
cmp "$app" "$work/extracted/$base/agent-wrapped"
test -x "$work/extracted/$base/agent-wrapped"
if [[ ${1:-} == --self-test ]]; then
  export LIBGL_ALWAYS_SOFTWARE=1
  timeout 100s dbus-run-session -- xvfb-run -a -s "-screen 0 1440x960x24" "$app" --self-test 2>&1 | tee "$work/test.log"
  grep -Fq 'Agent Wrapped self-test: PASS' "$work/test.log"
fi
sha256sum "dist/$base.deb" "dist/$base.tar.gz"
