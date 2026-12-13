"""Usage: pydump.py ROOT PACKAGE > dump.jsonl — one line per class/function (ast)."""
import ast, json, os, sys
root, package = sys.argv[1:]
def walk(node, rel, parent):
    for n in ast.iter_child_nodes(node):
        if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            kind = "class" if isinstance(n, ast.ClassDef) else ("method" if isinstance(parent, ast.ClassDef) else "func")
            top = parent is None or isinstance(parent, ast.ClassDef)
            start = min([n.lineno] + [d.lineno for d in n.decorator_list])
            print(json.dumps({"File": rel, "Kind": kind, "Recv": parent.name if isinstance(parent, ast.ClassDef) else "", "Name": n.name,
                              "Start": start, "End": n.end_lineno, "Top": top,
                              "Body": sorted({type(x).__name__.lower() for x in ast.walk(n) if isinstance(x, (ast.Raise, ast.Yield, ast.With, ast.Try, ast.Assert, ast.Lambda))})}))
            walk(n, rel, n)
def fail(error):
    raise error

for dp, dns, fns in os.walk(os.path.join(root, package), onerror=fail):
    dns[:] = [d for d in dns if not d.startswith(".")]
    for fn in sorted(fns):
        if fn.endswith(".py"):
            p = os.path.join(dp, fn)
            with open(p, "rb") as source:
                tree = ast.parse(source.read(), filename=p)
            walk(tree, os.path.relpath(p, root), None)
