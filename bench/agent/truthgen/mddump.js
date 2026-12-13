// Usage: node mddump.js ROOT > dump.jsonl — top-level ATX/setext headings (marked lexer), with section end lines.
const { Lexer } = require(process.env.MARKED_PATH || "marked");
const fs = require("fs"), path = require("path");
const root = process.argv[2];
function files(d) { return fs.readdirSync(d, { withFileTypes: true }).flatMap(e => e.name.startsWith(".") ? [] : e.isDirectory() ? files(path.join(d, e.name)) : /\.(md|markdown)$/.test(e.name) ? [path.join(d, e.name)] : []); }
for (const p of files(root)) {
  const src = fs.readFileSync(p, "utf8"), rel = path.relative(root, p);
  const total = src.split("\n").length - (src.endsWith("\n") ? 1 : 0);
  let off = 0; const hs = [];
  for (const t of Lexer.lex(src)) {
    if (t.type === "heading") hs.push({ File: rel, Depth: t.depth, Text: t.text, Start: src.slice(0, off).split("\n").length });
    off += t.raw.length;
  }
  hs.forEach((h, i) => { const nx = hs.slice(i + 1).find(o => o.Depth <= h.Depth); h.End = nx ? nx.Start - 1 : total; const par = hs.slice(0, i).reverse().find(o => o.Depth < h.Depth); h.Parent = par ? par.Text : ""; console.log(JSON.stringify(h)); });
}
