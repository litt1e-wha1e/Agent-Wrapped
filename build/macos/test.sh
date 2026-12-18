#!/bin/bash
# Test the exact same DMG on Intel and Apple Silicon, without user logs.
set -euo pipefail
[[ "$(uname -s)" == Darwin && "$#" -eq 1 && -f "$1" ]]
work=$(mktemp -d)
mount="$work/image"
cleanup() {
  if mount | grep -Fq " on $mount "; then hdiutil detach "$mount" || return; fi
  rm -rf "$work"
}
trap cleanup EXIT
hdiutil attach -readonly -nobrowse -noautoopen -mountpoint "$mount" "$1"
[[ "$(readlink "$mount/Applications")" == /Applications ]]
app="$work/Agent Wrapped.app"
ditto "$mount/Agent Wrapped.app" "$app"
hdiutil detach "$mount"
exe="$app/Contents/MacOS/AgentWrapped"
test -x "$exe"
test -s "$app/Contents/Resources/AppIcon.icns"
test -s "$app/Contents/Resources/LICENSE"
test -s "$app/Contents/Resources/THIRD_PARTY_NOTICES.txt"
plutil -lint "$app/Contents/Info.plist"
lipo "$exe" -verify_arch arm64 x86_64
codesign --verify --strict --all-architectures --verbose=2 "$app"
if LC_ALL=C grep -aEq '/Users/(runner|admin|buildkite)/|[A-Za-z]:\\Users\\' "$exe"; then
  echo "Unexpected build path in packaged binary" >&2
  exit 1
fi
echo "Desktop self-test on $(uname -m)"
python3 - "$exe" <<'PY'
import subprocess, sys
p = subprocess.run([sys.argv[1], '--self-test'], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=100)
print(p.stdout.decode(errors="replace"))
if p.returncode or b"Agent Wrapped self-test: PASS" not in p.stdout:
    raise SystemExit("macOS desktop self-test failed")
PY
