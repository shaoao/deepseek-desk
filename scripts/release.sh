#!/bin/bash
# Build the current version and publish it as a GitHub Release so the in-app
# updater (which reads the latest release from GitHub) always sees it.
#
# Usage: ./scripts/release.sh   (or ./scripts/package.sh --release)
# Requires: clean working tree synced with origin/main, and `gh` logged in.
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="$(sed -n 's/^const Version = "\([^"]*\)"/\1/p' internal/appui/app.go | head -1)"
ARCH="$(uname -m)"
TAG="v${VERSION}"
DMG="dist/DeepMac-${VERSION}-${ARCH}.dmg"

if [ -z "$VERSION" ]; then
  echo "cannot read version from internal/appui/app.go" >&2
  exit 1
fi
if ! command -v gh >/dev/null 2>&1; then
  echo "gh CLI is required to publish a release" >&2
  exit 1
fi
if ! gh auth status >/dev/null 2>&1; then
  echo "gh is not logged in; run 'gh auth login' first" >&2
  exit 1
fi
if [ -n "$(git status --porcelain)" ]; then
  echo "working tree is not clean; commit the changes before releasing ${VERSION}" >&2
  exit 1
fi
git fetch origin main --quiet
if [ "$(git rev-parse HEAD)" != "$(git rev-parse origin/main)" ]; then
  echo "local main is not synced with origin/main; push the commit before releasing ${VERSION}" >&2
  exit 1
fi

./scripts/package.sh
if [ ! -f "$DMG" ]; then
  echo "missing built image: $DMG" >&2
  exit 1
fi

NOTES="$(mktemp)"
trap 'rm -f "$NOTES"' EXIT
python3 - "$VERSION" >"$NOTES" <<'PY'
import re, sys
version = sys.argv[1]
src = open('internal/appui/updates.go', encoding='utf-8').read()
m = re.search(r'\{\s*Version: "' + re.escape(version) + r'".*?Items: \[\]string\{(.*?)\},\s*\},', src, re.S)
items = re.findall(r'"((?:[^"\\]|\\.)*)"', m.group(1)) if m else []
print(f"## DeepMac {version}\n")
for it in items:
    print(f"- {it}")
PY
if [ ! -s "$NOTES" ] || ! grep -q '^- ' "$NOTES"; then
  echo "no release notes found in internal/appui/updates.go for ${VERSION}" >&2
  exit 1
fi

if git rev-parse -q --verify "refs/tags/${TAG}" >/dev/null; then
  if [ "$(git rev-parse "${TAG}^{commit}")" != "$(git rev-parse HEAD)" ]; then
    echo "tag ${TAG} already exists on another commit" >&2
    exit 1
  fi
else
  git tag "${TAG}"
fi
if ! git ls-remote --exit-code --tags origin "refs/tags/${TAG}" >/dev/null 2>&1; then
  git push origin "refs/tags/${TAG}"
fi

if gh release view "${TAG}" >/dev/null 2>&1; then
  gh release upload "${TAG}" "$DMG" --clobber
  gh release edit "${TAG}" --title "DeepMac ${VERSION}" --notes-file "$NOTES"
else
  gh release create "${TAG}" "$DMG" --title "DeepMac ${VERSION}" --notes-file "$NOTES" --verify-tag
fi
echo "==> published https://github.com/shaoao/deepseek-desk/releases/tag/${TAG}"
