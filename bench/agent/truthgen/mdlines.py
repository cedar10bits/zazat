"""Usage: mdlines.py ROOT FILE_RE PHRASE — file:line of every line (code blocks included) containing PHRASE (case-sensitive) in .md files matching FILE_RE."""
import os, re, sys
root, file_re, phrase = sys.argv[1], re.compile(sys.argv[2]), sys.argv[3]
for fn in sorted(os.listdir(root)):
    if fn.endswith(".md") and file_re.search(fn):
        for i, line in enumerate(open(os.path.join(root, fn), encoding="utf-8"), 1):
            if phrase in line:
                print(f"{fn}:{i}")
