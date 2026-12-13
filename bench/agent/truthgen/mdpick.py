"""Usage: mdpick.py MD_DUMP ROOT FILE_RE N_TRAP N_OTHER SEED — file:line picks inside headed sections of files matching FILE_RE: N_TRAP lines whose nearest preceding `#`-prefixed line is inside a code fence (so it is not their heading), N_OTHER other lines; non-blank lines only."""
import json, os, random, re, sys
dump, root, file_re, nt, no, seed = sys.argv[1], sys.argv[2], re.compile(sys.argv[3]), int(sys.argv[4]), int(sys.argv[5]), int(sys.argv[6])
r = random.Random(seed)
hs = [json.loads(l) for l in open(dump)]
trap, other = [], []
for f in sorted({h["File"] for h in hs if file_re.search(h["File"])}):
    starts = {h["Start"] for h in hs if h["File"] == f}
    lines = open(os.path.join(root, f), encoding="utf-8").read().split("\n")
    last = None
    for i, x in enumerate(lines, 1):
        if re.match(r"#{1,6}\s", x):
            last = i
        if i in starts or not x.strip() or last is None or not any(h["File"] == f and h["Start"] <= i <= h["End"] for h in hs):
            continue
        (trap if last not in starts else other).append(f"{f}:{i}")
picks = r.sample(trap, nt) + r.sample(other, no)
r.shuffle(picks)
print("\n".join(picks))
