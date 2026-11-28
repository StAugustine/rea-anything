#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

gitleaks_version="8.30.1"
gitleaks="$root/.tools/bin/gitleaks-$gitleaks_version"
max_blob_bytes=5242880

checksum_for() {
  case "$1" in
    darwin_arm64) printf 'b40ab0ae55c505963e365f271a8d3846efbc170aa17f2607f13df610a9aeb6a5' ;;
    darwin_x64) printf 'dfe101a4db2255fc85120ac7f3d25e4342c3c20cf749f2c20a18081af1952709' ;;
    linux_arm64) printf 'e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080' ;;
    linux_x64) printf '551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb' ;;
    *) fail "no pinned gitleaks checksum for $1" ;;
  esac
}

ensure_gitleaks() {
  [ -x "$gitleaks" ] && return
  arch="$(go env GOARCH)"
  [ "$arch" = "amd64" ] && arch="x64"
  platform="$(go env GOOS)_$arch"
  expected="$(checksum_for "$platform")"
  asset="gitleaks_${gitleaks_version}_$platform.tar.gz"
  work="$(mktemp -d)"
  gh release download "v$gitleaks_version" -R gitleaks/gitleaks -D "$work" -p "$asset"
  printf '%s  %s\n' "$expected" "$work/$asset" | shasum -a 256 -c - >/dev/null || fail "gitleaks checksum mismatch"
  tar -xzf "$work/$asset" -C "$work" gitleaks
  mkdir -p "$root/.tools/bin"
  mv "$work/gitleaks" "$gitleaks"
  rm -rf "$work"
}

printf '== secrets in every commit\n'
ensure_gitleaks
"$gitleaks" git --no-banner --redact --log-opts="--all" --config "$root/.gitleaks.toml" "$root" || fail "gitleaks found secrets in history"

printf '== files that must never be committed\n'
paths="$(git log --all --pretty=format: --name-only | sort -u | sed '/^$/d')"
forbidden="$(printf '%s\n' "$paths" | grep -iE '(^|/)\.env($|\.)|\.(apk|aab|xapk|apks|ipa|exe|dll|dmg|pkg|msi|deb|rpm|appimage|jar|war|dex|so|dylib|pem|p12|pfx|keystore|jks)$|(^|/)(samples|data)/' || true)"
[ -z "$forbidden" ] || fail "history contains samples, env files or key material:
$forbidden"

printf '== large blobs\n'
large="$(git rev-list --all --objects | git cat-file --batch-check='%(objecttype) %(objectsize) %(rest)' | awk -v max="$max_blob_bytes" '$1 == "blob" && $2 > max { print $2, $3 }')"
[ -z "$large" ] || fail "history contains blobs over $max_blob_bytes bytes:
$large"

printf 'history audit passed (%s commits)\n' "$(git rev-list --all --count)"
