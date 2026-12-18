#!/bin/bash
# Surface a short compiler or synthetic test diagnostic on the public check.
set -euo pipefail
log=$(mktemp)
trap 'rm -f "$log"' EXIT
if ! bash "$@" 2>&1 | tee "$log"; then
  python3 - "$log" <<'PY'
from pathlib import Path
import sys
lines = [s.strip() for s in Path(sys.argv[1]).read_text(errors="replace").splitlines() if s.strip()]
errors = [s for s in lines if "error" in s.lower() or "FAIL" in s]
message = " | ".join(s[:240] for s in lines[-16:] + errors[-3:])[-2000:].replace("%", "%25")
print("::error::" + message)
PY
  exit 1
fi
