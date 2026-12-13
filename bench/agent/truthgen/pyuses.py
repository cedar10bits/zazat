"""Usage: pyuses.py ROOT SUBDIR NAME — top-level funcs/methods whose code (not comments/docstrings) uses NAME as a variable, argument or attribute."""
import ast, os, sys
root, sub, name = sys.argv[1:]
out = set()
def uses(n):
    for x in ast.walk(n):
        if (isinstance(x, ast.Name) and x.id == name) or (isinstance(x, ast.Attribute) and x.attr == name) or (isinstance(x, ast.arg) and x.arg == name):
            return True
    return False
def visit(node, cls):
    for n in ast.iter_child_nodes(node):
        if isinstance(n, ast.ClassDef):
            visit(n, n.name)
        elif isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)):
            if uses(n):
                out.add(f"{cls}.{n.name}" if cls else n.name)
for dp, dns, fns in os.walk(os.path.join(root, sub)):
    for fn in fns:
        if fn.endswith(".py"):
            visit(ast.parse(open(os.path.join(dp, fn), "rb").read()), None)
print("\n".join(sorted(out)))
