#!/usr/bin/env bash
set -euo pipefail

binary=$1
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

check() {
  local expected=$1 status=0
  shift
  "$binary" "$@" >"$tmp/out" 2>"$tmp/err" || status=$?
  tr -d '\r' <"$tmp/out" >"$tmp/output"
  tr -d '\r' <"$tmp/err" >"$tmp/error"
  if [[ $status != "$expected" ]]; then
    printf 'Expected exit %s, got %s: %s\n' "$expected" "$status" "$*" >&2
    cat "$tmp/output" "$tmp/error" >&2
    exit 1
  fi
}

contains() {
  if ! grep -q -- "$2" "$1"; then
    printf 'Expected %s in output:\n' "$2" >&2
    cat "$tmp/output" "$tmp/error" >&2
    exit 1
  fi
}

check 0 --version
contains "$tmp/output" SNAPSHOT
check 0 internal/cli/cli.go --name '^Run$'
contains "$tmp/output" 'func Run'
line=$(sed -n '1s/^\([0-9][0-9]*\).*/\1/p' "$tmp/output")
check 0 internal/cli/cli.go --grep 'func Run'
contains "$tmp/output" 'func Run'
check 0 "internal/cli/cli.go:$line" --body
contains "$tmp/output" 'func Run'
check 0 internal/cli/cli.go --name '^Run$' --json
if ! node -e '
const lines = require("fs").readFileSync(0, "utf8").trim().split("\n");
for (const line of lines) {
  const item = JSON.parse(line);
  if (!line.startsWith("{") || !item.kind || item.name !== "Run") process.exit(1);
}
' <"$tmp/output"; then
  cat "$tmp/output" "$tmp/error" >&2
  exit 1
fi
check 1 internal/cli/cli.go --name '^zazat_smoke_no_such_definition$'
contains "$tmp/error" 'zazat: no definitions found'
check 2 --zazat-smoke-invalid-option

check 0 internal/golang/testdata/funcs.go
contains "$tmp/output" 'Add'
contains "$tmp/output" 'Multi'
check 0 internal/python/testdata/funcs.py
contains "$tmp/output" 'add'
contains "$tmp/output" 'fetch'
check 0 internal/jsts/testdata/types.ts
contains "$tmp/output" 'User'
check 0 internal/jsts/testdata/generic.tsx
contains "$tmp/output" 'Generic'
check 0 internal/jsts/testdata/classes.js
contains "$tmp/output" 'handler'
check 0 internal/jsts/testdata/comp.jsx
contains "$tmp/output" 'Button'
check 0 internal/jsts/testdata/modern/ts/latest.ts
contains "$tmp/output" 'Variance'
check 0 internal/jsts/testdata/modern/js/latest.mjs
contains "$tmp/output" 'Latest'
check 0 internal/jsts/testdata/modern/js/jsx.js
contains "$tmp/output" 'Panel'
check 0 internal/markdown/testdata/sections.md
contains "$tmp/output" 'Title'
contains "$tmp/output" 'Child'
