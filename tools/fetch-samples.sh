#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

lock="$root/samples.lock"
usage="usage: tools/fetch-samples.sh [--set <name>] [--only <kind>]"
only=""
set_name=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --only) only="${2:?$usage}"; shift 2 ;;
    --set) set_name="${2:?$usage}"; shift 2 ;;
    *) printf '%s\n' "$usage" >&2; exit 2 ;;
  esac
done

set_of() {
  case "$1" in
    *:\ *) candidate="${1%%: *}" ;;
    *) candidate="" ;;
  esac
  case "$candidate" in
    "" | *[!a-z0-9-]*) printf '' ;;
    *) printf '%s' "$candidate" ;;
  esac
}

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

derive() {
  case "$1" in
    level-xapk)
      "$0" --only apk >/dev/null
      go -C "$root/tools/derive" run . xapk -apk "$root/samples/apk/org.woheller69.level_35.apk" -out "$2" \
        -package org.woheller69.level -name Level -version-code 35 -version-name 3.5
      ;;
    planted-asar)
      go -C "$root/tools/derive" run . planted-asar -out "$2"
      ;;
    *) return 1 ;;
  esac
}

digest_of() {
  shasum -a 256 "$1" | cut -d ' ' -f 1
}

fetched=0
while IFS='	' read -r kind file sha256 license url purpose; do
  [ "$kind" = "kind" ] && continue
  [ -n "$kind" ] || continue
  [ -z "$only" ] || [ "$only" = "$kind" ] || continue
  [ "$(set_of "$purpose")" = "$set_name" ] || continue
  case "$kind/$file" in
    *..* | */*/*) fail "unsafe sample path $kind/$file" ;;
  esac
  case "$url" in
    https://* | derived:*) ;;
    *) fail "$kind/$file: only https sources and derived recipes are allowed" ;;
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
  case "$url" in
    derived:*) derive "${url#derived:}" "$partial" || { rm -f "$partial"; fail "$kind/$file: recipe ${url#derived:} failed"; } ;;
    *) curl -fsSL --proto '=https' --tlsv1.2 -o "$partial" "$url" || { rm -f "$partial"; fail "$kind/$file: download failed from $url"; } ;;
  esac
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

[ "$fetched" -gt 0 ] || fail "no samples matched${only:+ kind $only}${set_name:+ in set $set_name}"
printf '%s samples verified\n' "$fetched"
