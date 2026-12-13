"""Usage: pymembers.py FILE CLASS — directly defined methods and assigned fields."""
import ast
from pathlib import Path
import sys

path, name = sys.argv[1:]
tree = ast.parse(Path(path).read_bytes(), filename=path)
cls = next(node for node in tree.body if isinstance(node, ast.ClassDef) and node.name == name)
functions = (ast.FunctionDef, ast.AsyncFunctionDef)
scopes = (*functions, ast.ClassDef, ast.Lambda)


def assignments(node):
    for child in ast.iter_child_nodes(node):
        if isinstance(child, (ast.Assign, ast.AnnAssign)):
            targets = child.targets if isinstance(child, ast.Assign) else [child.target]
            for target in targets:
                yield from leaves(target)
        if not isinstance(child, scopes):
            yield from assignments(child)


def leaves(target):
    if isinstance(target, (ast.List, ast.Tuple)):
        for child in target.elts:
            yield from leaves(child)
    elif isinstance(target, ast.Starred):
        yield from leaves(target.value)
    else:
        yield target


methods = [node for node in cls.body if isinstance(node, functions)]
method_names = {node.name for node in methods}
fields = {target.id for target in assignments(cls) if isinstance(target, ast.Name)}
fields.update(
    target.attr
    for method in methods
    for target in assignments(method)
    if isinstance(target, ast.Attribute)
    and isinstance(target.value, ast.Name)
    and target.value.id == "self"
    and target.attr not in method_names
)
for member in sorted({f"method {name}" for name in method_names} | {f"field {name}" for name in fields}):
    print(member)
