# jq -rs -f summary.jq simulated.jsonl
def pct(p): sort | .[((length - 1) * p | floor)];
def k: (. / 1000 * 10 | round / 10 | tostring) + "k";
def row($label; $rows; $fmt):
  [$label, ($rows | length | tostring),
   ($rows | map(.["today_\($fmt)_trunc"]) | (map(select(.)) | length) * 100 / length | round | tostring) + "%",
   ($rows | map(.["today_\($fmt)"]) | "\(pct(0.5) | k)/\(pct(0.9) | k)"),
   ($rows | map(.["full_\($fmt)"]) | "\(pct(0.5) | k)/\(pct(0.9) | k)")]
  + ([8000, 12000, 16000, 24000, 32000] | map(. as $b |
      ($rows | map(.["\($fmt)_\($b)"][3]) | (map(select(.)) | length) * 100 / length | round | tostring) + "% "
      + ($rows | map(.["\($fmt)_\($b)"][0]) | pct(0.9) | k)))
  | join(" | ");
"| group | n | today cut | today p50/p90 | full p50/p90 | 8k cut p90 | 12k | 16k | 24k | 32k |",
"|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|",
(["list", "body", "grep"][] as $kind | ["text", "json"][] as $fmt |
  (map(select(.kind == $kind)) as $rows | "| " + row("\($kind) \($fmt) all"; $rows; $fmt) + " |"),
  (map(select(.kind == $kind)) | group_by(.family)[] as $rows | "| " + row("  \($rows[0].family) \($fmt)"; $rows; $fmt) + " |")),
(group_by(.corpus)[] as $rows | ["text"][] as $fmt | "| " + row("corpus \($rows[0].corpus) \($fmt)"; $rows; $fmt) + " |")
