#!/usr/bin/env python3
"""Compare --grep per-definition cap rules on the measured grep queries.

Usage: greprules.py ZAZAT simulated.jsonl
"""
import json, sys
import measure as m

m.ZAZAT, res = sys.argv[1], sys.argv[2]

def emit(chunks, B, capfn):
    used = 0; full = 0; capped = 0; shown = 0; ho = False
    for i, (h, ls) in enumerate(chunks):
        c = capfn(used, ls)
        body = sum(ls[:c]) + (m.GREP_MARK if len(ls) > c else 0)
        if not ho and used + h + body <= B:
            used += h + body; shown += 1
            if len(ls) > c: capped += 1
            else: full += 1
            continue
        ho = True
        if used + h <= B or i == 0:
            used += h; shown += 1
        else:
            break
    return full, shown, capped

def lines_fit(ls, room):
    t = 0
    for i, l in enumerate(ls):
        if t + l > room: return i
        t += l
    return len(ls)

B = 16000
rules = {
  "fixed10": lambda chunks: (lambda used, ls: 10),
  "greedy-half": lambda chunks: (lambda used, ls: max(10, lines_fit(ls, (B - used) // 2))),
  "greedy-all": lambda chunks: (lambda used, ls: max(10, lines_fit(ls, B - used - 200))),
}
def water(chunks):
    def cost(c): return sum(h + sum(ls[:c]) + (m.GREP_MARK if len(ls) > c else 0) for h, ls in chunks)
    maxn = max(len(ls) for _, ls in chunks)
    if cost(maxn) <= B: cap = maxn
    elif cost(10) > B: cap = 10
    else:
        lo, hi = 10, maxn
        while lo < hi:
            mid = (lo + hi + 1) // 2
            if cost(mid) <= B: lo = mid
            else: hi = mid - 1
        cap = lo
    return lambda used, ls: cap
rules["water"] = water
tot = {k: [0, 0, 0, 0] for k in rules}
for line in open(res):
    r = json.loads(line)
    if r["kind"] != "grep": continue
    root = m.corpora()[r["corpus"]]
    out, _, _ = m.run(r["args"] + ["--no-limit"], root)
    ch = m.text_grep_chunks(out)
    for k, f in rules.items():
        full, shown, capped = emit(ch, B, f(ch))
        t = tot[k]; t[0] += full; t[1] += shown; t[2] += capped; t[3] += (full == len(ch))
print("rule: defs with all matches, defs shown, defs capped, queries complete (of 117) @16k")
for k, t in tot.items(): print(k, t)
