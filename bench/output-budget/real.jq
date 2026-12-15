# jq -rs -f real.jq real.jsonl
def pct(p): sort | .[((length - 1) * p | floor)];
def share(f): (map(select(f)) | length) * 100 / length | round | tostring + "%";
def k: (. / 1000 * 10 | round / 10 | tostring) + "k";
def pages: map(select(.text.cut) | .pages) | if length == 0 then "-" else "\(pct(0.5))/\(pct(0.9))/\(max)" end;
def row($label):
  "| \($label) | \(length) | \(share(.today_text_trunc)) | \(share(.text.cut)) | \(share(.today_json_trunc)) | \(share(.json.cut)) | \(map(.text.bytes) | pct(0.9) | k)/\(map(.text.bytes) | max | k) | \(pages) |";
"| family | n | text cut before | text cut | JSON cut before | JSON cut | text p90/max | pages p50/p90/max |",
"|---|---:|---:|---:|---:|---:|---:|---:|",
(group_by(.family)[] | row(.[0].family)),
row("all")
