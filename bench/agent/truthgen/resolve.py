"""Usage: resolve.py DUMP.jsonl [STMT]  < file:line list
Prints Recv.Name (or Name) of the top-level func/method enclosing each line,
keeping only those whose body has STMT when given."""
import json, sys
defs = [json.loads(l) for l in open(sys.argv[1])]
stmt = sys.argv[2] if len(sys.argv) > 2 else None
out = set()
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    f, n = line.rsplit(":", 1)
    n = int(n)
    hit = [d for d in defs if d["File"] == f and d["Kind"] in ("func", "method") and d.get("Top", True) and d["Start"] <= n <= d["End"]]
    if not hit:
        print("NOHIT", line, file=sys.stderr)
        continue
    d = hit[0]
    if stmt and stmt not in (d.get("Body") or []):
        continue
    out.add(f'{d["Recv"]}.{d["Name"]}' if d["Recv"] else d["Name"])
print("\n".join(sorted(out)))
