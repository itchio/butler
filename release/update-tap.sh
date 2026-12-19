#!/usr/bin/env bash
# Regenerates Formula/butler.rb in the Homebrew tap for a tagged release.
#
# usage: release/update-tap.sh <tag> <zip-dir>
#
# env:
#   TAP_TOKEN  token with contents:write on the tap repo (required unless DRY_RUN=1)
#   TAP_REPO   tap repository, default itchio/homebrew-tap
#   DRY_RUN=1  print the rendered formula to stdout, touch nothing else
set -euo pipefail

if [ $# -ne 2 ]; then
  echo "usage: $0 <tag> <zip-dir>" >&2
  exit 2
fi

tag=$1
zipdir=$2
version=${tag#v}
tap_repo=${TAP_REPO:-itchio/homebrew-tap}
here=$(cd "$(dirname "$0")" && pwd)

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

for z in darwin-universal linux-amd64 linux-arm64; do
  if [ ! -f "$zipdir/butler-$z.zip" ]; then
    # partial deploys (workflow_dispatch inputs) can't produce a complete formula
    echo "::warning::butler-$z.zip missing in $zipdir, not updating the Homebrew tap"
    exit 0
  fi
done

render() {
  sed \
    -e "s/@VERSION@/$version/g" \
    -e "s/@SHA_DARWIN_UNIVERSAL@/$(sha256 "$zipdir/butler-darwin-universal.zip")/" \
    -e "s/@SHA_LINUX_AMD64@/$(sha256 "$zipdir/butler-linux-amd64.zip")/" \
    -e "s/@SHA_LINUX_ARM64@/$(sha256 "$zipdir/butler-linux-arm64.zip")/" \
    "$here/homebrew/butler.rb.tmpl"
}

if [ "${DRY_RUN:-}" = "1" ]; then
  render
  exit 0
fi

: "${TAP_TOKEN:?TAP_TOKEN is required}"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

git clone --quiet --depth 1 "https://x-access-token:${TAP_TOKEN}@github.com/${tap_repo}.git" "$work/tap"
mkdir -p "$work/tap/Formula"
render > "$work/tap/Formula/butler.rb"

cd "$work/tap"
if git diff --quiet && [ -z "$(git status --porcelain)" ]; then
  echo "Tap already up to date for $version"
  exit 0
fi

git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
git add Formula/butler.rb
git commit --quiet -m "butler $version"
git push --quiet origin HEAD
echo "Updated $tap_repo to butler $version"
