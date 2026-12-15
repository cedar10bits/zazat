#!/usr/bin/env python3
"""Simulate --skip continuation paging under a byte budget.

Usage: paging.py ZAZAT simulated.jsonl BUDGET [BUDGET...]
"""
import json, sys
import measure as m

m.ZAZAT, res, budgets = sys.argv[1], sys.argv[2], [int(b) for b in sys.argv[3:]]


def body_defs(listing, bodyjson):
    heads = [len(l) for l in m.text_lines(listing)]
    out = []
    for h, line in zip(heads, bodyjson.decode().splitlines()):
        o = json.loads(line)
        out.append(dict(h=h, path=o["path"], s=o["start_line"], e=o["end_line"],
                        ls=[m.clip(len(x.encode())) + 1 for x in o.get("body", "").split("\n")]))
    return out


def body_page(defs, s, B):
    """Return (next start or None, partial index or None, uncovered nonblank lines needing Read)."""
    used = 0
    prev = {}
    complete = []
    headings_only = False
    partial = None
    for i in range(s, len(defs)):
        d = defs[i]
        sep = 1 if i > s else 0
        p = prev.get(d["path"])
        if p and d["s"] >= p[0] and d["e"] <= p[1]:
            if used + sep + d["h"] > B and i > s:
                break
            used += sep + d["h"]
            complete.append(True)
            continue
        chunk = sep + d["h"] + sum(d["ls"])
        if not headings_only and used + chunk <= B:
            used += chunk
            prev[d["path"]] = (d["s"], d["e"])
            complete.append(True)
            continue
        if i == s:
            used += d["h"]
            n = 0
            for l in d["ls"]:
                if used + l > B:
                    break
                used += l
                n += 1
            used += m.BODY_MARK
            if n:
                prev[d["path"]] = (d["s"], d["s"] + n - 1)
            partial = (i, d["s"] + n - 1)
            headings_only = True
            complete.append(False)
            continue
        headings_only = True
        if used + sep + d["h"] > B:
            break
        used += sep + d["h"]
        complete.append(False)
    nxt = None
    for j, c in enumerate(complete):
        if not c and (partial is None or s + j != partial[0]):
            nxt = s + j
            break
    if nxt is None and s + len(complete) < len(defs):
        nxt = s + len(complete)
    uncovered = 0
    if partial:
        i, last = partial
        d = defs[i]
        covered = set()
        for k in range(i + 1, len(defs)):
            o = defs[k]
            if o["path"] == d["path"] and o["s"] >= d["s"] and o["e"] <= d["e"]:
                covered.update(range(o["s"], o["e"] + 1))
        for row in range(last + 1, d["e"] + 1):
            if row not in covered and row - d["s"] < len(d["ls"]) and d["ls"][row - d["s"]] > 2:
                uncovered += 1
    return nxt, partial, uncovered


def pages(defs, B, page):
    s, n, reads, partials = 0, 0, 0, 0
    while s is not None and s < len(defs):
        nxt, partial, unc = page(defs, s, B)
        n += 1
        if partial:
            partials += 1
            reads += unc > 0
        if nxt is None:
            break
        s = nxt
    return n, partials, reads


def list_page(sizes, s, B):
    used = 0
    for i in range(s, len(sizes)):
        if used + sizes[i] > B and i > s:
            return i, None, 0
        used += sizes[i]
    return None, None, 0


def main():
    rows = [json.loads(l) for l in open(res)]
    for B in budgets:
        stats = {}
        for r in rows:
            root = m.corpora()[r["corpus"]]
            if r["kind"] == "body":
                listing, _, _ = m.run([a for a in r["args"] if a != "--body"] + ["--no-limit"], root)
                bj, _, _ = m.run(r["args"] + ["--json", "--no-limit"], root)
                n, partials, reads = pages(body_defs(listing, bj), B, body_page)
            elif r["kind"] == "list":
                full, _, _ = m.run(r["args"] + ["--no-limit"], root)
                n, partials, reads = pages([len(l) for l in m.text_lines(full)], B, list_page)
            else:
                continue
            st = stats.setdefault(r["family"], [])
            st.append((n, partials, reads))
        for fam, st in sorted(stats.items()):
            cut = [x for x in st if x[0] > 1]
            ns = sorted(x[0] for x in cut) or [0]
            print(B, fam, "queries", len(st), "cut", len(cut),
                  "pages p50/p90/max", ns[len(ns) // 2], ns[int((len(ns) - 1) * 0.9)], ns[-1],
                  "queries with a partial page", sum(1 for x in st if x[1]),
                  "queries needing Read for unseen lines", sum(1 for x in st if x[2]))


if __name__ == "__main__":
    main()
