#!/bin/bash
set -euo pipefail
W=$(cd "$(dirname "$0")" && pwd)
mode=${1:?usage: drive.sh help\|guide [outdir]}
case $mode in help|guide) ;; *) echo 'mode must be help or guide' >&2; exit 1;; esac
OUT=${2:-$W/out}
if [[ -f "$OUT/.mode" && $(cat "$OUT/.mode") != "$mode" ]]; then
  echo "output directory has a different prompt mode: $OUT" >&2
  exit 1
fi
mkdir -p "$OUT/warmup"
REPS=${REPS:-5}
if [[ ! $REPS =~ ^(0|[1-9][0-9]*)$ ]]; then
  echo "REPS must be a nonnegative integer" >&2
  exit 2
fi
tasks=(g1 g2 g3 g4 g5 p1 p2 p3 p4 s1 s2 s3 s4 m1 m2 m3 m4)
perms=("r old new" "old new r" "new r old" "r new old" "new old r" "old r new")
for a in r old new; do "$W/run.sh" "$mode" "$OUT/warmup" "$a" g5 w; done
k=0
for ((rep=1; rep<=REPS; rep++)); do
  order=$(printf '%s\n' "${tasks[@]}" | perl -MList::Util=shuffle -e "srand($rep); print shuffle(<STDIN>)")
  for t in $order; do
    for a in ${perms[$((k % 6))]}; do "$W/run.sh" "$mode" "$OUT" "$a" "$t" "$rep"; done
    k=$((k + 1))
  done
done
"$W/summarize.sh" "$OUT"
