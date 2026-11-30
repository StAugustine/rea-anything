#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

dirs="runner mcp-gate mcp-findings unpack"

trees() {
  if [ "$#" -gt 0 ]; then
    commit="$(git rev-parse --verify "$1^{commit}")"
    for dir in $dirs; do
      git rev-parse "$commit:$dir"
    done
    return
  fi
  index="$(mktemp)"
  trap 'rm -f "$index"' EXIT
  GIT_INDEX_FILE="$index" git read-tree HEAD
  GIT_INDEX_FILE="$index" git add -A -- $dirs
  for dir in $dirs; do
    GIT_INDEX_FILE="$index" git write-tree --prefix="$dir/"
  done
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum; else shasum -a 256; fi
}

trees "$@" | sha256 | cut -c1-64
