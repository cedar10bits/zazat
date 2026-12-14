#!/bin/bash
set -euo pipefail
S=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/zazat-lic-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/cache" "$tmp/goroot" "$tmp/deps"
cat > "$tmp/bin/go" <<'MOCK'
#!/bin/bash
case "$1 ${2:-}" in
  "env GOMODCACHE") echo "$FAKE_CACHE" ;;
  "env GOROOT") echo "$FAKE_GOROOT" ;;
  "version -m")
    [[ -f $3 ]] || exit 1
    printf '%s: go1.27.4\n' "$3"
    printf '\tmod\texample.com/app\t(devel)\n'
    printf '%b' "$(cat "$FAKE_DEPS_DIR/$(basename "$3")" 2>/dev/null)" ;;
esac
MOCK
chmod +x "$tmp/bin/go"
export PATH="$tmp/bin:$PATH" FAKE_CACHE="$tmp/cache" FAKE_GOROOT="$tmp/goroot" FAKE_DEPS_DIR="$tmp/deps"

echo 'GO LICENSE TEXT' > "$tmp/goroot/LICENSE"
mkdir -p "$tmp/cache/github.com/!big!corp/lib@v1.0.0" "$tmp/cache/example.org/plain@v2.0.0" "$tmp/cache/example.org/bare@v1.0.0"
echo 'BIGCORP MIT' > "$tmp/cache/github.com/!big!corp/lib@v1.0.0/LICENSE"
echo 'BIGCORP NOTICE' > "$tmp/cache/github.com/!big!corp/lib@v1.0.0/NOTICE"
echo 'PLAIN COPYING' > "$tmp/cache/example.org/plain@v2.0.0/COPYING.txt"
echo 'x' > "$tmp/cache/example.org/bare@v1.0.0/README.md"

touch "$tmp/app" "$tmp/app-amd64" "$tmp/app-arm64"
deps() { printf '%s' "$1" > "$tmp/deps/app"; }
dep() { printf '\\tdep\\t%s\\t%s\\th1:abc=\\n' "$1" "$2"; }
local_dep='\tdep\texample.com/shim\tv0.0.0\t\n\t=>\t./shim\t\n'
remote_dep='\tdep\texample.com/orig\tv1.0.0\t\n\t=>\texample.org/plain\tv2.0.0\th1:abc=\n'

deps "$(dep github.com/BigCorp/lib v1.0.0)$(dep example.org/plain v2.0.0)$local_dep"
"$S/third-party-licenses.sh" "$tmp/out" "$tmp/app"
grep -q 'GO LICENSE TEXT' "$tmp/out"
grep -q 'BIGCORP MIT' "$tmp/out"
grep -q 'BIGCORP NOTICE' "$tmp/out"
grep -q 'PLAIN COPYING' "$tmp/out"
grep -q 'github.com/BigCorp/lib v1.0.0: NOTICE' "$tmp/out"
grep -Fxq 'internal/gitignore/LICENSE' "$tmp/out"
if grep -q 'example.com/shim' "$tmp/out"; then exit 1; fi

deps "$remote_dep"
"$S/third-party-licenses.sh" "$tmp/out" "$tmp/app"
grep -q 'example.org/plain v2.0.0: COPYING.txt' "$tmp/out"

rm "$tmp/out"
deps "$(dep example.org/bare v1.0.0)"
if "$S/third-party-licenses.sh" "$tmp/out" "$tmp/app" 2> "$tmp/err"; then exit 1; fi
grep -q 'no license file for example.org/bare@v1.0.0' "$tmp/err"
[[ ! -e $tmp/out ]]

deps "$(dep example.org/absent v1.0.0)"
if "$S/third-party-licenses.sh" "$tmp/out" "$tmp/app" 2> "$tmp/err"; then exit 1; fi
grep -q 'module not in cache: example.org/absent@v1.0.0' "$tmp/err"

printf '%s' "$(dep github.com/BigCorp/lib v1.0.0)" > "$tmp/deps/app-amd64"
printf '%s' "$(dep example.org/plain v2.0.0)$(dep github.com/BigCorp/lib v1.0.0)" > "$tmp/deps/app-arm64"
"$S/third-party-licenses.sh" "$tmp/out" "$tmp/app-amd64" "$tmp/app-arm64"
grep -q 'PLAIN COPYING' "$tmp/out"
[[ $(grep -c 'BIGCORP MIT' "$tmp/out") -eq 1 ]]

deps "$(dep github.com/BigCorp/lib v1.0.0)"
rm -f "$tmp/out"
if "$S/third-party-licenses.sh" "$tmp/out" "$tmp/app" "$tmp/missing" 2> "$tmp/err"; then exit 1; fi
[[ ! -e $tmp/out ]]

rm "$tmp/goroot/LICENSE"
deps ""
if "$S/third-party-licenses.sh" "$tmp/out" "$tmp/app" 2> "$tmp/err"; then exit 1; fi
grep -q 'missing Go license' "$tmp/err"
if "$S/third-party-licenses.sh" 2> /dev/null; then exit 1; fi
