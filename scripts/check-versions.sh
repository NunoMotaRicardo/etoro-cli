#!/usr/bin/env bash
# Verify every plugin manifest parses cleanly, carries the same name and SemVer,
# references existing logo/icon assets (square RGBA PNG >= 128x128), and that no
# stray root plugin.json exists to shadow .antigravity-plugin/plugin.json.
# On a tag build (GITHUB_REF_TYPE=tag, or pass --tag vX.Y.Z) also verify the tag
# matches that version and CHANGELOG.md has a "## [X.Y.Z]" section.
set -euo pipefail
cd "$(dirname "$0")/.."

MANIFESTS=(
  .antigravity-plugin/plugin.json
  .claude-plugin/plugin.json
  .codex-plugin/plugin.json
  .cursor-plugin/plugin.json
  gemini-extension.json
)

tag=""
if [[ "${1:-}" == "--tag" ]]; then
  tag="${2:?--tag needs a value}"
elif [[ -n "${1:-}" ]]; then
  tag="$1"
elif [[ "${GITHUB_REF_TYPE:-}" == "tag" ]]; then
  tag="${GITHUB_REF_NAME:-}"
fi

if [[ -e plugin.json ]]; then
  echo "ERROR: root plugin.json must not exist (it shadows .antigravity-plugin/plugin.json)" >&2
  exit 1
fi

version_of() {
  sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$1" | head -n1
}

ref=""
status=0
for m in "${MANIFESTS[@]}"; do
  if [[ ! -f "$m" ]]; then
    echo "ERROR: missing manifest $m" >&2
    status=1
    continue
  fi
  v="$(version_of "$m")"
  if [[ -z "$v" ]]; then
    echo "ERROR: no version found in $m" >&2
    status=1
    continue
  fi
  echo "$m: $v"
  if [[ -z "$ref" ]]; then ref="$v"; elif [[ "$v" != "$ref" ]]; then
    echo "ERROR: $m has $v but expected $ref" >&2
    status=1
  fi
done
[[ $status -eq 0 ]] || exit 1

if [[ ! "$ref" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "ERROR: '$ref' is not a plain SemVer X.Y.Z" >&2
  exit 1
fi

PY="$(command -v python3 || command -v python || true)"
if [[ -n "$PY" ]]; then
  "$PY" - "${MANIFESTS[@]}" <<'PY'
import json
import struct
import sys
from pathlib import Path

root = Path(".")
manifests = [Path(p) for p in sys.argv[1:]]
names = set()

def check_asset(rel: str, source: Path, require_png: bool = False):
    clean = rel[2:] if rel.startswith("./") else rel
    target = root / clean
    if not target.is_file():
        raise SystemExit(f"ERROR: {source}: referenced asset missing: {rel}")
    if require_png or target.suffix.lower() == ".png":
        data = target.read_bytes()
        if data[:8] != b"\x89PNG\r\n\x1a\n":
            raise SystemExit(f"ERROR: {source}: {rel} is not a valid PNG")
        w, h, _bd, ct = struct.unpack(">IIBB", data[16:26])
        if w != h or w < 128 or ct != 6:
            raise SystemExit(
                f"ERROR: {source}: {rel} must be square RGBA PNG >= 128x128 (got {w}x{h}, color_type={ct})"
            )

for path in manifests:
    try:
        doc = json.loads(path.read_text(encoding="utf-8"))
    except Exception as exc:
        raise SystemExit(f"ERROR: invalid JSON in {path}: {exc}")
    name = doc.get("name")
    if not name:
        raise SystemExit(f"ERROR: {path}: missing 'name'")
    names.add(name)

    if path.as_posix() == ".antigravity-plugin/plugin.json":
        logo = doc.get("logo", "")
        if not logo:
            raise SystemExit(f"ERROR: {path}: missing 'logo'")
        if logo.startswith("./"):
            raise SystemExit(f"ERROR: {path}: 'logo' must not start with './'")
        check_asset(logo, path, require_png=True)
        prompts = doc.get("suggestedPrompts", [])
        if not isinstance(prompts, list) or not (1 <= len(prompts) <= 3):
            raise SystemExit(f"ERROR: {path}: 'suggestedPrompts' must have 1-3 entries")

    if path.as_posix() == ".cursor-plugin/plugin.json":
        if doc.get("logo"):
            check_asset(doc["logo"], path)

    if path.as_posix() == ".codex-plugin/plugin.json":
        skills = doc.get("skills", "")
        if not skills.startswith("./"):
            raise SystemExit(f"ERROR: {path}: 'skills' must start with './'")
        iface = doc.get("interface", {})
        for field, need_png in (("logo", True), ("composerIcon", False)):
            val = iface.get(field, "")
            if not val or not val.startswith("./"):
                raise SystemExit(f"ERROR: {path}: interface.{field} must start with './'")
            check_asset(val, path, require_png=need_png)

if len(names) != 1:
    raise SystemExit(f"ERROR: manifest names disagree: {sorted(names)}")
PY
fi

if [[ -n "$tag" ]]; then
  if [[ "$tag" != "v$ref" ]]; then
    echo "ERROR: tag $tag does not match manifest version v$ref" >&2
    exit 1
  fi
  if ! grep -qE "^## \[$ref\]" CHANGELOG.md; then
    echo "ERROR: CHANGELOG.md has no '## [$ref]' section" >&2
    exit 1
  fi
  echo "tag $tag OK"
fi
echo "versions OK ($ref)"
