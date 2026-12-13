"""Usage: picklines.py DUMP FILE_RE STMT N_WITH N_WITHOUT SEED (STMT "-" matches all)."""
from collections import defaultdict
import json
import random
import re
import sys

dump, file_pattern, stmt, n_with, n_without, seed = sys.argv[1:]
file_re = re.compile(file_pattern)
rng = random.Random(int(seed))
by_file = defaultdict(list)
with open(dump, encoding="utf-8") as source:
    for definition in map(json.loads, source):
        if definition["Kind"] in ("func", "method") and definition.get("Top", True):
            by_file[definition["File"]].append(definition)

matching, other = [], []
for path, definitions in sorted(by_file.items()):
    if not file_re.search(path) or path.endswith("_test.go"):
        continue
    for definition in sorted(definitions, key=lambda d: d["Start"]):
        start, end = definition["Start"], definition["End"]
        if end - start < 4:
            continue
        overlaps = [d for d in definitions if d is not definition and d["Start"] < end and d["End"] >= start + 2]
        lines = {line for line in range(start + 2, end)
                 if not any(d["Start"] <= line <= d["End"] for d in overlaps)}
        if lines:
            group = matching if stmt == "-" or stmt in definition.get("Body", []) else other
            group.append((path, start, end, lines))

picks = rng.sample(matching, int(n_with)) + rng.sample(other, int(n_without))
rng.shuffle(picks)
for path, start, end, lines in picks:
    line = rng.randint(start + 2, end - 1)
    while line not in lines:
        line = rng.randint(start + 2, end - 1)
    print(f"{path}:{line}")
