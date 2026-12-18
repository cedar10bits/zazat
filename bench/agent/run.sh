#!/bin/bash
set -euo pipefail
W=$(cd "$(dirname "$0")" && pwd)
if [[ $# -ne 5 ]]; then
  echo "usage: run.sh help|guide OUT ARM TASK REP" >&2
  exit 2
fi
mode=$1 out=$2 arm=$3 t=$4 rep=$5
case $mode in help|guide) ;; *) echo 'mode must be help or guide' >&2; exit 1;; esac
case $arm in r|zazat) ;; *) echo 'unknown arm' >&2; exit 1;; esac
case $t in g*) repo=go;; p*) repo=py;; s*) repo=ts;; m*) repo=md;; *) echo 'unknown task' >&2; exit 1;; esac
out=$(cd "$2" && pwd) || { echo "cannot access output directory: $2" >&2; exit 1; }
[[ $t =~ ^(g[1-5]|[psm][1-4])$ && $rep =~ ^([1-9][0-9]*|w)$ ]] || exit 2
if [[ ! -f "$out/.mode" ]]; then
  printf '%s\n' "$mode" > "$out/.mode"
fi
if [[ $(cat "$out/.mode") != "$mode" ]]; then
  echo "output directory has a different prompt mode: $out" >&2
  exit 1
fi
o=$out/$arm-$t-$rep
if [ -s "$o.ans" ] && [ -f "$o.time" ] && jq -e '.rc == 0' "$o.time" > /dev/null; then exit 0; fi
claude=${CLAUDE_BIN:-claude}
claude=$(command -v "$claude") || exit 1
case $claude in /*) ;; *) claude="$(pwd)/$claude";; esac
cc=$("$claude" --version | awk '{print $1}')
[[ -n $cc ]] || { echo 'Claude Code version is empty' >&2; exit 1; }
cd "${REPOS_DIR:-$W/repos}/$repo" || exit 1
status=$(git status --porcelain)
[ -z "$status" ] || { echo "dirty repo $repo before $arm $t $rep" >&2; exit 1; }
if [ "$arm" = r ]; then
  head="Shell tools available: rg and grep."
  extra=(--disallowedTools "Bash(zazat:*)" "Bash(zat:*)")
  zt=""
else
  if [ "$mode" = help ]; then
    head='Shell tools available: rg, grep, and zazat (a source definition lister; run `zazat --help` for usage).'
  else
    head=$(cat "$W/zazat-guide.txt")
  fi
  extra=()
  zt=",Bash(zazat:*)"
fi
p="$head

$(cat "$W/tasks/$t.txt")"
allow="Read,Grep,Glob,Bash(rg:*),Bash(grep:*),Bash(cat:*),Bash(ls:*),Bash(find:*),Bash(head:*),Bash(tail:*),Bash(wc:*),Bash(sort:*),Bash(uniq:*),Bash(cut:*),Bash(awk:*),Bash(sed:*)$zt"
s=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
rc=0
: > "$o.ans"
export CLAUDE_CODE_DISABLE_CLAUDE_MDS=1
if [[ $arm != r ]]; then export PATH="$W/bin/$arm:$PATH"; fi
"$claude" -p "$p" \
  --model "${MODEL:-claude-sonnet-5-5}" --setting-sources project --strict-mcp-config --tools "Read,Grep,Glob,Bash" \
  --allowedTools "$allow" ${extra[@]+"${extra[@]}"} --output-format stream-json --verbose < /dev/null > "$o.jsonl" 2> "$o.err" || rc=$?
e=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
jq -nc --argjson start "$s" --argjson end "$e" --argjson rc "$rc" --arg cc "$cc" '{start:$start,end:$end,rc:$rc,cc:$cc}' > "$o.time"
status=$(git status --porcelain)
[ -z "$status" ] || { echo "repo $repo dirtied by $arm $t $rep; inspect it before continuing" >&2; exit 1; }
if [ "$rc" -ne 0 ]; then
  echo "$arm $t $rep rc=$rc" >&2
  exit "$rc"
fi
jq -er 'select(.type=="result")|.result | strings' "$o.jsonl" > "$o.ans" || exit 1
d=$(perl -e "printf '%.0f', $e - $s")
echo "$arm $t $rep rc=$rc ${d}s"
