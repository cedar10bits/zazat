"""Usage: mdresolve.py MD_DUMP < file:line list — text of the innermost heading whose section contains each line."""
import json, sys
hs = [json.loads(l) for l in open(sys.argv[1])]
out = set()
for line in sys.stdin:
    if not line.strip():
        continue
    f, n = line.strip().rsplit(":", 1)
    n = int(n)
    c = [h for h in hs if h["File"] == f and h["Start"] <= n <= h["End"]]
    if not c:
        print("NOHIT", line.strip(), file=sys.stderr); continue
    out.add(max(c, key=lambda h: h["Start"])["Text"])
print("\n".join(sorted(out)))
