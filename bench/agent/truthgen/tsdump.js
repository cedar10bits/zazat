// Usage: node tsdump.js ROOT > dump.jsonl — classes, interfaces, functions, class/interface members.
const ts = require(process.env.TYPESCRIPT_PATH || "typescript");
const fs = require("fs"), path = require("path");
const root = process.argv[2];
function files(d) { return fs.readdirSync(d, { withFileTypes: true }).flatMap(e => e.isDirectory() ? files(path.join(d, e.name)) : e.name.endsWith(".ts") && !e.name.endsWith(".d.ts") ? [path.join(d, e.name)] : []); }
for (const p of files(root)) {
  const rel = path.relative(root, p), src = fs.readFileSync(p, "utf8");
  const sf = ts.createSourceFile(p, src, ts.ScriptTarget.Latest, true);
  const ln = pos => sf.getLineAndCharacterOfPosition(pos).line + 1;
  const emit = (o, n) => console.log(JSON.stringify({ File: rel, Start: ln(n.getStart(sf)), End: ln(n.end), ...o }));
  const nm = n => n.name ? n.name.getText(sf) : (ts.isConstructorDeclaration(n) ? "constructor" : "?");
  function visit(n, top) {
    if (ts.isClassDeclaration(n) || ts.isInterfaceDeclaration(n)) {
      const k = ts.isClassDeclaration(n) ? "class" : "interface";
      emit({ Kind: k, Recv: "", Name: nm(n) }, n);
      for (const m of n.members) {
        const kind = ts.isMethodDeclaration(m) || ts.isMethodSignature(m) || ts.isConstructorDeclaration(m) ? "method" : ts.isGetAccessor(m) ? "getter" : ts.isSetAccessor(m) ? "setter" : ts.isPropertyDeclaration(m) || ts.isPropertySignature(m) ? "property" : "other";
        emit({ Kind: kind, Recv: nm(n), Name: nm(m), Opt: !!m.questionToken }, m);
      }
      return;
    }
    if (ts.isFunctionDeclaration(n)) { emit({ Kind: "func", Recv: "", Name: nm(n) }, n); return; }
    if (top && ts.isVariableStatement(n)) for (const d of n.declarationList.declarations) if (d.initializer && (ts.isArrowFunction(d.initializer) || ts.isFunctionExpression(d.initializer))) emit({ Kind: "func", Recv: "", Name: nm(d) }, n);
    if (ts.isModuleDeclaration(n) || ts.isModuleBlock(n)) ts.forEachChild(n, c => visit(c, true));
  }
  ts.forEachChild(sf, c => visit(c, true));
}
