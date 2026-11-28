#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

lock="$root/samples.lock"
only=""
if [ "${1:-}" = "--only" ]; then
  only="${2:?usage: tools/fetch-samples.sh [--only <kind>]}"
fi

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

digest_of() {
  shasum -a 256 "$1" | cut -d ' ' -f 1
}

fetched=0
while IFS='	' read -r kind file sha256 license url purpose; do
  [ "$kind" = "kind" ] && continue
  [ -n "$kind" ] || continue
  [ -z "$only" ] || [ "$only" = "$kind" ] || continue
  case "$kind/$file" in
    *..* | */*/*) fail "unsafe sample path $kind/$file" ;;
  esac
  case "$url" in
    https://*) ;;
    *) fail "$kind/$file: only https sources are allowed" ;;
  esac
  [ -n "$license" ] && [ -n "$purpose" ] || fail "$kind/$file: license and purpose are required"
  target="$root/samples/$kind/$file"
  if [ -f "$target" ] && [ "$(digest_of "$target")" = "$sha256" ]; then
    printf 'ok      %s/%s\n' "$kind" "$file"
    fetched=$((fetched + 1))
    continue
  fi
  mkdir -p "$root/samples/$kind"
  partial="$target.partial"
  curl -fsSL --proto '=https' --tlsv1.2 -o "$partial" "$url" || { rm -f "$partial"; fail "$kind/$file: download failed from $url"; }
  actual="$(digest_of "$partial")"
  if [ "$actual" != "$sha256" ]; then
    rm -f "$partial"
    fail "$kind/$file: sha256 is $actual, samples.lock says $sha256"
  fi
  chmod 0644 "$partial"
  mv "$partial" "$target"
  printf 'fetched %s/%s\n' "$kind" "$file"
  fetched=$((fetched + 1))
done <"$lock"

[ "$fetched" -gt 0 ] || fail "no samples matched${only:+ kind $only}"
printf '%s samples verified\n' "$fetched"
