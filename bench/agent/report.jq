# input: slurped summary.jsonl. Per-task and per-arm medians.
def med: map(select(. != null)) | sort | if length == 0 then null elif length % 2 == 1 then .[length/2|floor] else (.[length/2-1] + .[length/2]) / 2 end;
def lang: .[0:1] | {"g":"Go","p":"Python","s":"TS","m":"Markdown"}[.];
def r2: if . != null then . * 100 | round / 100 else null end;
[group_by(.t)[] | . as $g | {t: $g[0].t, lang: ($g[0].t|lang)} + ([group_by(.a)[] | {(.[0].a): {n: length, ok: ([.[]|select(.ok)]|length), lenient: (if all(.[]; has("lenient")) then ([.[]|select(.lenient)]|length) else null end), calls: (map(.calls)|med), zz: (map(.zz)|med), chars: (map(.chars)|med), in: (map(.in)|med), out: (map(.out)|med), wall: (map(.wall)|med|r2), cost: (map(.cost)|med)}}] | add)]
