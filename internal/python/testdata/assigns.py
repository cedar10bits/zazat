import os

X: int = 1
MAX_SIZE = 100
PI = 3.14
NAME = "zazat"
FLAG = True
NOTHING = None
NEG = -1
POS = +2.5
FSTR = f"x{y}"
PLAIN_F = f"x"
CONCAT = "a" "b"
PAREN = (
    1
)
TRIPLE = """a
b"""
REF = os.sep
lower = 1
Mixed_Case = 2
_PRIVATE = 3
V1 = 4
annotated: list[str] = []
only_annotation: int
CONST_ANN: Final
Y = Z = 2
a, b = 1, 2
A, (B, C) = 1, (2, 3)
[E, F] = 3, 4
*rest, LAST = items
P, Q = pair
obj.attr = 1
obj.attr2: int = 2
d["k"] = 1
counter += 1
_ = ignored
for i in range(3):
    LOOP = i
if os.name == "nt":
    SEP = "\\"
else:
    SEP = "/"
try:
    import json
except ImportError:
    json = None
type Alias = int
type Generic[T] = list[T]
if (n := 10) > 5:
    pass
