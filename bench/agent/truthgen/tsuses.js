// Usage: node tsuses.js ROOT SUBDIR NAME — Class.member / function whose code uses identifier NAME (not comments).
const ts = require(process.env.TYPESCRIPT_PATH || "typescript");
const fs = require("fs"), path = require("path");
const [root, sub, name] = process.argv.slice(2);
function files(d) { return fs.readdirSync(d, { withFileTypes: true }).flatMap(e => e.isDirectory() ? files(path.join(d, e.name)) : e.name.endsWith(".ts") && !e.name.endsWith(".d.ts") ? [path.join(d, e.name)] : []); }
const out = new Set();
const uses = n => { let f = false; (function w(x) { if (ts.isIdentifier(x) && x.text === name) f = true; else ts.forEachChild(x, w); })(n); return f; };
const target = path.join(root, sub);
for (const p of fs.statSync(target).isDirectory() ? files(target) : [target]) {
  const sf = ts.createSourceFile(p, fs.readFileSync(p, "utf8"), ts.ScriptTarget.Latest, true);
  const nm = n => n.name ? n.name.getText(sf) : "constructor";
  (function visit(n) {
    if (ts.isClassDeclaration(n)) { for (const m of n.members) if (!ts.isPropertyDeclaration(m) && (m.body) && uses(m.body)) out.add(`${nm(n)}.${nm(m)}`); return; }
    if (ts.isFunctionDeclaration(n) && n.body && uses(n.body)) { out.add(nm(n)); return; }
    if (ts.isVariableStatement(n)) for (const d of n.declarationList.declarations) if (d.initializer && (ts.isArrowFunction(d.initializer) || ts.isFunctionExpression(d.initializer)) && uses(d.initializer.body)) out.add(nm(d));
    if (ts.isModuleDeclaration(n) || ts.isModuleBlock(n) || ts.isSourceFile(n)) ts.forEachChild(n, visit);
  })(sf);
}
console.log([...out].sort().join("\n"));
