#!/bin/bash
set -euo pipefail
shopt -s nullglob
W=$(cd "$(dirname "$0")" && pwd)
D=${1:?usage: summarize.sh OUTDIR}
summary=$(mktemp "$D/.summary.XXXXXX")
answer= expected=
trap 'rm -f "$summary" ${answer:+"$answer"} ${expected:+"$expected"}' EXIT
export LC_ALL=C

norm() {
  sed -E '
    s/`//g; s/\*\*//g; s/^[[:space:]]*([-*+][[:space:]]+|[0-9]+[.)][[:space:]]+)?//
    s/^#+[[:space:]]+//; s/^func[[:space:]]+//
    s/^\(([[:alnum:]_]+[[:space:]]+)?\*?([[:alnum:]_]+)(\[[^]]*\])?\)([.]|[[:space:]]*)/\2./
    s/^\*//; s/[[:space:]]+$//; s/\(\)$//; /^$/d
  ' "$1" | sort -u
}

answer=$(mktemp "$D/.answer.XXXXXX")
expected=$(mktemp "$D/.expected.XXXXXX")
for f in "$D"/*.jsonl; do
  b=$(basename "$f" .jsonl)
  [[ $b != summary ]] || continue
  IFS=- read -r a t r <<< "$b"
  norm "$W/tasks/$t.truth" > "$expected"
  ans="$D/$b.ans"
  [[ -f "$ans" ]] || ans=/dev/null
  awk '!(NF >= 4 && /[.!?:;][[:space:]]*$/)' "$ans" | norm /dev/stdin > "$answer"
  fn=$(comm -13 "$answer" "$expected" | awk 'END {print NR}')
  fp=$(comm -23 "$answer" "$expected" | awk 'END {print NR}')
  timing=null
  if [[ -f "$D/$b.time" ]]; then
    timing=$(jq -c '{wall:(.end-.start), rc}' "$D/$b.time")
  fi
  jq -sc --arg a "$a" --arg t "$t" --arg r "$r" --argjson fn "$fn" --argjson fp "$fp" --argjson timing "$timing" '
    (first(.[]|select(.type=="result")) // null) as $result
    | [.[]|select(.type=="assistant")|.message.content[]?|select(.type=="tool_use")] as $tools
    | [.[]|select(.type=="user")|.message.content[]?|select(.type=="tool_result")|.content
       |if type=="string" then . else (map(.text//"")|join("")) end|length] as $chars
    | $result.usage as $usage
    | {a:$a,t:$t,r:$r,ok:($timing.rc==0 and $fn==0 and $fp==0),fn:$fn,fp:$fp,
       wall:$timing.wall,rc:$timing.rc,
       in:([$usage.input_tokens,$usage.cache_creation_input_tokens,$usage.cache_read_input_tokens]|add),
       cwrite:$usage.cache_creation_input_tokens,cread:$usage.cache_read_input_tokens,
       out:$usage.output_tokens,turns:$result.num_turns,calls:($tools|length),
       bash:([$tools[]|select(.name=="Bash")]|length),read:([$tools[]|select(.name=="Read")]|length),
       grep:([$tools[]|select(.name=="Grep" or .name=="Glob")]|length),
       zz:([$tools[]|select(.name=="Bash")|.input.command // ""|[match("(^|[^[:alnum:]_./-])zazat\\b";"g")]|length]|add // 0),
       denied:($result.permission_denials|length),chars:($chars|add // 0),
       cost:$result.total_cost_usd,api_ms:$result.duration_api_ms}
  ' "$f" >> "$summary"
done
mv "$summary" "$D/summary.jsonl"
