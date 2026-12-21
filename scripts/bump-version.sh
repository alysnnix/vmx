#!/usr/bin/env bash
set -euo pipefail

# Synchronizes the vmx version across Go, Nix, SVGs, landing page, docs, and llms.txt.
# Usage: ./scripts/bump-version.sh <new-version> (e.g. 0.5.0 or v0.5.0)

if [ "$#" -ne 1 ]; then
  echo "usage: $0 <version>" >&2
  exit 1
fi

NEW="${1#v}"
if ! printf '%s' "$NEW" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'; then
  echo "error: invalid semver '$1' (expected X.Y.Z)" >&2
  exit 1
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

replace_version() {
  local file="$1"
  [ -f "$file" ] || { echo "error: missing $file" >&2; exit 1; }
  python3 - "$file" "$NEW" <<'PY'
import re, sys
path, new = sys.argv[1], sys.argv[2]
text = open(path, "r", encoding="utf-8").read()
semver = r'[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?'
if path.endswith("main.go"):
    out = re.sub(r'(var version = ")' + semver + r'"', rf'\g<1>{new}"', text)
elif path.endswith("flake.nix"):
    out = re.sub(r'(version = ")' + semver + r'";', rf'\g<1>{new}";', text)
elif path.endswith("config.ts"):
    out = re.sub(r"(export const VERSION = ')" + semver + r"';", rf"\g<1>{new}';", text)
else:
    out = re.sub(r'\bv' + semver + r'\b', f'v{new}', text)
    out = re.sub(r'("softwareVersion":\s*")' + semver + r'"', rf'\g<1>{new}"', out)
if out != text:
    open(path, "w", encoding="utf-8").write(out)
PY
}

TARGETS=(
  cmd/vmx/main.go
  flake.nix
  site/src/i18n/config.ts
  site/public/llms.txt
)

for f in "${TARGETS[@]}"; do
  replace_version "$f"
done

echo "Synced vmx version to v${NEW} across ${#TARGETS[@]} files."
