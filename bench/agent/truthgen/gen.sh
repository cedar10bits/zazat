#!/bin/bash
set -euo pipefail
T=$(cd "$(dirname "$0")" && pwd)
W=$(dirname "$T")
tasks="$W/tasks"
check=false
repick=false
case ${1:-} in
  --check) check=true; shift ;;
  --repick) repick=true; shift ;;
esac
if [[ $# -ne 0 ]]; then
  echo "usage: gen.sh [--check | --repick]" >&2
  exit 2
fi
R=$(cd "${REPOS_DIR:-$W/repos}" && pwd)
O=$(mktemp -d "${TMPDIR:-/tmp}/zazat-gen.XXXXXX")
trap 'rm -rf "$O"' EXIT
mkdir "$O/dump"
export GOCACHE="${GOCACHE:-$W/src/go-cache}"
export NODE_PATH="$W/src/node/node_modules${NODE_PATH:+:$NODE_PATH}"
PY=("${PYTHON_BIN:-python3}" -I)

(cd "$T/godump" && go build -o "$O/godump" .)
"$O/godump" "$R/go" > "$O/dump/go.jsonl"
"${PY[@]}" "$T/pydump.py" "$R/py" asyncio > "$O/dump/py.jsonl"
node "$T/tsdump.js" "$R/ts" > "$O/dump/ts.jsonl"
node "$T/mddump.js" "$R/md" > "$O/dump/md.jsonl"
G=$O/dump/go.jsonl P=$O/dump/py.jsonl S=$O/dump/ts.jsonl M=$O/dump/md.jsonl
q() { LC_ALL=C sort -u; }
gofuncs='select((.Kind=="func" or .Kind=="method") and (.File|endswith("_test.go")|not))|(if .Recv!="" then .Recv+"." else "" end)+.Name'
if $repick; then
  "${PY[@]}" "$T/picklines.py" "$G" '^net/http/' select 10 10 "${SEED:-1}" > "$O/g1.lines"
else
  cp "$tasks/g1.lines" "$O/g1.lines"
fi
"${PY[@]}" "$T/resolve.py" "$G" select < "$O/g1.lines" > "$O/g1.truth"
jq -r 'select((.File|test("^crypto/tls/[^/]+$")) and (.Name|startswith("read")))|'"$gofuncs" "$G" | q > "$O/g2.truth"
jq -r 'select(.Kind=="field" and .Recv=="g" and .File=="runtime/runtime2.go" and .Type=="bool")|.Name' "$G" | q > "$O/g3.truth"
jq -r 'select((.File|test("^net/http/[^/]+$")) and ((.Body//[])|index("go")))|'"$gofuncs" "$G" | q > "$O/g4.truth"
"$O/godump" -uses closemu "$R/go/database/sql" | q > "$O/g5.truth"
if $repick; then
  "${PY[@]}" "$T/picklines.py" "$P" '^asyncio/' raise 10 10 "${SEED:-1}" > "$O/p1.lines"
else
  cp "$tasks/p1.lines" "$O/p1.lines"
fi
"${PY[@]}" "$T/resolve.py" "$P" raise < "$O/p1.lines" > "$O/p1.truth"
jq -r 'select((.Kind=="func" or .Kind=="method") and .Top and (.File|startswith("asyncio/")) and (.Name|startswith("_make")))|(if .Recv!="" then .Recv+"." else "" end)+.Name' "$P" | q > "$O/p2.truth"
"${PY[@]}" "$T/pyuses.py" "$R/py" http headers | q > "$O/p3.truth"
"${PY[@]}" "$T/pymembers.py" "$R/py/asyncio/base_events.py" Server | q > "$O/p4.truth"
if $repick; then
  "${PY[@]}" "$T/picklines.py" "$S" '^(utilities|commandLineParser|moduleNameResolver)\.ts$' - 15 0 "${SEED:-1}" > "$O/s1.lines"
else
  cp "$tasks/s1.lines" "$O/s1.lines"
fi
"${PY[@]}" "$T/resolve.py" "$S" < "$O/s1.lines" > "$O/s1.truth"
node "$T/tsuses.js" "$R/ts" moduleNameResolver.ts onlyRecordFailures | q > "$O/s2.truth"
jq -r 'select(.File=="types.ts" and .Recv=="SourceFile" and .Opt)|.Name' "$S" | q > "$O/s3.truth"
jq -r 'select(.File=="parser.ts" and .Kind=="func" and (.Name|startswith("parseType")))|.Name' "$S" | q > "$O/s4.truth"
if $repick; then
  "${PY[@]}" "$T/mdpick.py" "$M" "$R/md" '^ch\d' 5 15 "${SEED:-1}" > "$O/m1.lines"
else
  cp "$tasks/m1.lines" "$O/m1.lines"
fi
"${PY[@]}" "$T/mdresolve.py" "$M" < "$O/m1.lines" > "$O/m1.truth"
jq -r 'select((.File|test("^ch\\d")) and (.Text|contains("Error")))|.Text' "$M" | q > "$O/m2.truth"
"${PY[@]}" "$T/mdlines.py" "$R/md" '^ch\d' 'trpl::' > "$O/m3.lines"
"${PY[@]}" "$T/mdresolve.py" "$M" < "$O/m3.lines" > "$O/m3.truth"
jq -r 'select((.File|test("^ch\\d")) and .Depth==3 and (.End-.Start+1)>=200)|.Text' "$M" | q > "$O/m4.truth"

suffix='Answer with the deduplicated set, one entry per line, and nothing else: no bullets, numbering, explanations, file paths or code fences.'
status=0
for tmpl in "$tasks"/*.tmpl; do
  id=$(basename "$tmpl" .tmpl)
  case $id in
    g1) awk 'NR%4==1 {if (NR>1) print ""; printf "goroutine %d [runnable]:\n", (NR+3)/4}
             {printf "\t/usr/local/go/src/%s\n", $0}' "$O/$id.lines" ;;
    p1) sed 's@^@DEBUG /usr/local/lib/python3.15/@' "$O/$id.lines" ;;
    s1) sed 's@^@    at /build/TypeScript/src/compiler/@; s/$/:1/' "$O/$id.lines" ;;
    m1) cat "$O/$id.lines" ;;
  esac > "$O/frames"
  {
    awk '$0=="@LINES@" {while ((getline frame < frames) > 0) print frame; next}
         {print}
         BEGIN {frames = ARGV[2]; ARGC = 2}' "$tmpl" "$O/frames"
    printf '\n%s\n' "$suffix"
  } > "$O/$id.txt"
  exts=(truth txt)
  if [[ -f "$O/$id.lines" ]]; then exts+=(lines); fi
  for ext in "${exts[@]}"; do
    file=$id.$ext
    if $check; then
      diff -u "$tasks/$file" "$O/$file" || status=1
    else
      cp "$O/$file" "$tasks/$file"
    fi
  done
done
exit "$status"
