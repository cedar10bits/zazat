#!/usr/bin/env python3
"""Run the queries recorded by measure.py with a zazat that has the output
budget, and page every cut text output with --skip.

Usage: real.py ZAZAT simulated.jsonl OUT.jsonl
"""
import json, re, subprocess, sys
import measure

ZAZAT, SIMULATED, OUT = sys.argv[1:4]

SHOWN = re.compile(r"definitions? (\d+)(?:-(\d+))? of (\d+) shown(?:, (\d+) without)?")
SKIP = re.compile(r"add --skip (\d+) to continue")
MAX_PAGES = 400


def run(args, cwd):
    p = subprocess.run([ZAZAT] + args, cwd=cwd, capture_output=True)
    return p.stdout, p.stderr.decode("utf-8", "replace")


def page(args, cwd):
    out, err = run(args, cwd)
    m = SHOWN.search(err)
    shown = len(measure.text_lines(out)) if not m else int(m.group(2) or m.group(1)) - int(m.group(1)) + 1
    skip = SKIP.search(err)
    return dict(bytes=len(out), cut=bool(m), shown=shown, incomplete=int(m.group(4) or 0) if m else 0,
                skip=int(skip.group(1)) if skip else None)


def main():
    with open(SIMULATED) as f, open(OUT, "w") as out:
        for line in f:
            rec = json.loads(line)
            root = measure.corpora()[rec["corpus"]]
            text, js = page(rec["args"], root), page(rec["args"] + ["--json"], root)
            pages = 1
            skip = text["skip"]
            while skip is not None and pages < MAX_PAGES:
                pages += 1
                skip = page(rec["args"] + ["--skip", str(skip)], root)["skip"]
            out.write(json.dumps(dict(corpus=rec["corpus"], family=rec["family"], kind=rec["kind"], args=rec["args"],
                                      ndefs=rec["ndefs"], full_text=rec["full_text"], today_text=rec["today_text"],
                                      today_text_trunc=rec["today_text_trunc"], today_json_trunc=rec["today_json_trunc"],
                                      text=text, json=js, pages=pages)) + "\n")


if __name__ == "__main__":
    main()
