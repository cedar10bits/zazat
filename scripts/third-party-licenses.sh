#!/bin/bash
# Usage: third-party-licenses.sh OUTPUT BINARY...
# Bundles licenses for the Go toolchain, linked modules, and in-repo third-party code.
set -euo pipefail
[[ $# -ge 2 ]] || { echo "usage: $0 OUTPUT BINARY..." >&2; exit 2; }
out=$1
shift
cache=$(go env GOMODCACHE)
goroot=$(go env GOROOT)
repo=$(cd "$(dirname "$0")/.." && pwd)

section() {
  printf '================================================================\n%s\n================================================================\n\n' "$1"
  cat "$2"
  printf '\n'
}

escape() { LC_ALL=C awk '{ for (i = 1; i <= length($0); i++) { c = substr($0, i, 1); printf "%s", (c ~ /[A-Z]/ ? "!" tolower(c) : c) } print "" }' <<< "$1"; }

buildinfo=$(for bin in "$@"; do go version -m "$bin" || exit 1; done)

tmp=$(mktemp "${TMPDIR:-/tmp}/licenses.XXXXXX")
trap 'rm -f "$tmp"' EXIT

[[ -f $goroot/LICENSE ]] || { echo "missing Go license: $goroot/LICENSE" >&2; exit 1; }
section "Go (standard library and runtime)" "$goroot/LICENSE" > "$tmp"

# Replaced modules are licensed under their replacement; local (./ or ../) replacements such as tscshim are the repo's own code.
while IFS=$'\t' read -r path ver sum; do
  [[ -n ${sum:-} ]] || continue
  dir=$cache/$(escape "$path")@$ver
  [[ -d $dir ]] || { echo "module not in cache: $path@$ver ($dir)" >&2; exit 1; }
  found=0
  while IFS= read -r file; do
    found=1
    section "$path $ver: ${file#"$dir"/}" "$file" >> "$tmp"
  done < <(find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) | LC_ALL=C sort)
  [[ $found -eq 1 ]] || { echo "no license file for $path@$ver in $dir" >&2; exit 1; }
done < <(printf '%s\n' "$buildinfo" | awk -F'\t' '
  function flush() { if (pending != "") print pending; pending = "" }
  $2 == "dep" { flush(); if ($5 != "") print $3 "\t" $4 "\t" $5; else pending = $3 "\t" $4 "\t" }
  $2 == "=>" { if ($3 !~ /^\.\.?\//) pending = $3 "\t" $4 "\t" $5; else pending = ""; flush() }
  END { flush() }' | LC_ALL=C sort -u)

for file in "$repo"/internal/*/LICENSE; do
  [[ -f $file ]] || continue
  section "${file#"$repo"/}" "$file" >> "$tmp"
done

chmod 644 "$tmp"
mv "$tmp" "$out"
trap - EXIT
