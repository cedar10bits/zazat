#!/usr/bin/env python3
"""Measure output sizes of a zazat built before the output budget and
simulate byte budgets on its --no-limit output.

Usage: measure.py ZAZAT OUT.jsonl
"""
import functools, json, os, random, re, subprocess, sys

# ZAZAT is the binary run(); importers set it before calling run().
ZAZAT = None
REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))


@functools.cache
def corpora():
    return {
        "quic-go": os.environ.get("QUIC_GO", os.path.join(REPO, "..", "quic-go")),
        "goroot": subprocess.check_output(["go", "env", "GOROOT"], text=True).strip() + "/src",
        "pystd": os.environ.get("PYSTD") or subprocess.check_output(["python3.15", "-c", "import sysconfig; print(sysconfig.get_path('stdlib'))"], text=True).strip(),
        "ts": REPO + "/bench/agent/repos/ts",
    }

EXT = {"quic-go": (".go",), "goroot": (".go",), "pystd": (".py",), "ts": (".ts",)}
BUDGETS = [8000, 12000, 16000, 24000, 32000]
COLS = 1000
MARK = len("[... 12345 bytes omitted (--max-columns 0)]")
GREP_MARK = len("\t... 12 more matching lines\n")
BODY_MARK = len("... lines 1234-5678 omitted (--no-limit)\n")
FLOOR = 10


def run(args, cwd):
    p = subprocess.run([ZAZAT] + args, cwd=cwd, capture_output=True)
    return p.stdout, p.stderr.decode("utf-8", "replace"), p.returncode


def clip(n):
    return n if n <= COLS + MARK else COLS + MARK


def text_lines(b):
    return [l + b"\n" for l in b.split(b"\n")[:-1]] if b else []


def sim(chunks, B, sep, grep):
    """chunks: list of (head, [content line sizes]). Returns (bytes, shown, full, truncated)."""
    if not chunks:
        return 0, 0, 0, False
    cap = None
    if grep:
        def cost(c):
            t = 0
            for h, ls in chunks:
                t += h + sum(ls[:c]) + (GREP_MARK if len(ls) > c else 0)
            return t
        maxn = max(len(ls) for _, ls in chunks)
        if cost(maxn) <= B:
            cap = maxn
        elif cost(FLOOR) > B:
            cap = FLOOR
        else:
            lo, hi = FLOOR, maxn
            while lo < hi:
                mid = (lo + hi + 1) // 2
                if cost(mid) <= B:
                    lo = mid
                else:
                    hi = mid - 1
            cap = lo
    used = shown = full = 0
    headings_only = False
    trunc = False
    for i, (h, ls) in enumerate(chunks):
        s = sep if i else 0
        if grep:
            body = sum(ls[:cap]) + (GREP_MARK if len(ls) > cap else 0)
            if len(ls) > cap:
                trunc = True
        else:
            body = sum(ls)
        if not headings_only and used + s + h + body <= B:
            used += s + h + body
            shown += 1
            full += 1
            continue
        if i == 0:
            used += h
            for l in ls:
                if used + l > B:
                    break
                used += l
            used += BODY_MARK
            shown += 1
            headings_only = True
            trunc = True
            continue
        if ls:
            headings_only = True
        if used + s + h <= B:
            used += s + h
            shown += 1
            trunc = trunc or bool(ls)
        else:
            trunc = True
            break
    return used, shown, full, trunc or shown < len(chunks)


def jbase(o):
    o = dict(o)
    for k in ("body", "body_bytes_omitted", "matches", "matches_omitted"):
        o.pop(k, None)
    return len(json.dumps(o, ensure_ascii=False, separators=(",", ":"))) + 1


def jstr(s):
    return len(json.dumps(s, ensure_ascii=False))


def json_chunks(out, kind):
    chunks = []
    for line in out.decode().splitlines():
        o = json.loads(line)
        h = jbase(o)
        if kind == "body":
            lines = o.get("body", "").split("\n")
            n = sum(clip(len(l.encode())) + 1 for l in lines) + len(',"body":""') + sum(jstr(l) - 2 - len(l) for l in lines)
            chunks.append((h, [n]))
        elif kind == "grep":
            ms = [len(',{"line":,"text":}') + len(str(m["line"])) + jstr(m["text"]) - len(m["text"].encode()) + clip(len(m["text"].encode())) for m in o.get("matches", [])]
            chunks.append((h + len(',"matches":[]'), ms))
        else:
            chunks.append((h, []))
    return chunks


def text_body_chunks(listing, bodyjson):
    heads = [len(l) for l in text_lines(listing)]
    objs = [json.loads(l) for l in bodyjson.decode().splitlines()]
    chunks = []
    prev = {}
    for h, o in zip(heads, objs):
        p = prev.get(o["path"])
        if p and o["start_line"] >= p[0] and o["end_line"] <= p[1]:
            chunks.append((h, []))
            continue
        prev[o["path"]] = (o["start_line"], o["end_line"])
        chunks.append((h, [clip(len(l.encode())) + 1 for l in o.get("body", "").split("\n")]))
    return chunks


MATCH = re.compile(rb"^\d+\t")


def text_grep_chunks(out):
    chunks = []
    for l in text_lines(out):
        if MATCH.match(l):
            chunks[-1][1].append(clip(len(l) - 1) + 1)
        else:
            chunks.append((len(l), []))
    return chunks


TRUNC = re.compile(r"showing \d+ of|cut at \d+ (lines|per)")


def measure(rec, args, cwd, kind):
    full_t, _, code = run(args + ["--no-limit"], cwd)
    if code != 0 or not full_t:
        return None
    today_t, err_t, _ = run(args, cwd)
    full_j, _, _ = run(args + ["--json", "--no-limit"], cwd)
    today_j, err_j, _ = run(args + ["--json"], cwd)
    if kind == "body":
        listing, _, _ = run([a for a in args if a != "--body"] + ["--no-limit"], cwd)
        tchunks = text_body_chunks(listing, full_j)
    elif kind == "grep":
        tchunks = text_grep_chunks(full_t)
    else:
        tchunks = [(len(l), []) for l in text_lines(full_t)]
    jchunks = json_chunks(full_j, kind)
    rec.update(kind=kind, args=args, ndefs=len(tchunks),
               full_text=len(full_t), full_json=len(full_j),
               today_text=len(today_t), today_text_trunc=bool(TRUNC.search(err_t)),
               today_json=len(today_j), today_json_trunc=bool(TRUNC.search(err_j)),
               maxmatches=max((len(ls) for _, ls in tchunks), default=0) if kind == "grep" else None)
    for B in BUDGETS:
        sep = 1 if kind == "body" else 0
        rec[f"text_{B}"] = sim(tchunks, B, sep, kind == "grep")
        rec[f"json_{B}"] = sim(jchunks, B, 0, kind == "grep")
    return rec


IDENT = re.compile(r"[A-Za-z_][A-Za-z0-9_]{3,}")
KEYWORDS = {"func", "return", "self", "None", "True", "False", "const", "import", "from", "class", "def", "type", "struct", "string", "this", "function", "export", "else", "case", "break", "range", "interface", "readonly", "undefined", "number", "boolean", "with", "elif", "pass", "continue", "while", "lambda", "async", "await", "yield", "default", "switch", "package", "chan", "defer", "select", "error", "nil"}


def main():
    global ZAZAT
    ZAZAT, out_path = sys.argv[1], sys.argv[2]
    rnd = random.Random(1)
    out = open(out_path, "w")
    for name, root in corpora().items():
        files, dirs = [], set()
        for d, ds, fs in os.walk(root):
            ds[:] = [x for x in ds if not x.startswith(".") and x not in ("testdata", "node_modules")]
            for f in fs:
                if f.endswith(EXT[name]):
                    p = os.path.relpath(os.path.join(d, f), root)
                    files.append(p)
                    dirs.add(os.path.dirname(p) or ".")
        files.sort()
        dirs = sorted(dirs)
        allnames = run([".", "--no-limit", "--json"], root)[0].decode().splitlines()
        defs = [json.loads(l) for l in rnd.sample(allnames, 200)]

        def rand_ident():
            while True:
                f = rnd.choice(files)
                try:
                    ls = open(os.path.join(root, f), encoding="utf-8", errors="replace").read().splitlines()
                except OSError:
                    continue
                if not ls:
                    continue
                ids = [i for i in IDENT.findall(rnd.choice(ls)) if i not in KEYWORDS]
                if ids:
                    return f, rnd.choice(ids)

        queries = []
        for d in rnd.sample(dirs, min(20, len(dirs))):
            queries.append(("list-dir", [d], "list"))
        for f in rnd.sample(files, 20):
            queries.append(("list-file", [f], "list"))
        for o in defs[:15]:
            queries.append(("list-name-root", [".", "--name", "^" + re.escape(o["name"]) + "$"], "list"))
        for o in defs[15:35]:
            line = rnd.randint(o["start_line"], o["end_line"])
            queries.append(("body-line", [f'{o["path"]}:{line}', "--body"], "body"))
        for o in defs[35:45]:
            queries.append(("body-name-root", [".", "--name", "^" + re.escape(o["name"]) + "$", "--body"], "body"))
        for f in rnd.sample(files, 10):
            queries.append(("body-file", [f, "--body"], "body"))
        for _ in range(20):
            f, ident = rand_ident()
            queries.append(("grep-dir", [os.path.dirname(f) or ".", "--grep", ident], "grep"))
        for _ in range(10):
            f, ident = rand_ident()
            queries.append(("grep-root", [".", "--grep", ident], "grep"))
        for family, args, kind in queries:
            rec = measure({"corpus": name, "family": family}, args, root, kind)
            if rec:
                out.write(json.dumps(rec) + "\n")
                out.flush()


if __name__ == "__main__":
    main()
