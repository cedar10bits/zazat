package extract

import (
	"bytes"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// File is the per-file state handed to hooks.
type File struct {
	Src      []byte
	x        *Extractor
	cursor   *sitter.TreeCursor
	aux      map[string][]sitter.Node
	comments []sitter.Node
	leading  []sitter.Node
}

// Kid is a child node with its field name ("" when it has none).
type Kid struct {
	Node  sitter.Node
	Field string
}

func (f *File) Text(n *sitter.Node) string { return n.Utf8Text(f.Src) }

// Aux returns, in document order, the nodes of a capture used outside
// definition patterns.
func (f *File) Aux(name string) []sitter.Node { return f.aux[name] }

// Kids lists the children of n in one pass; per-child Child calls are not
// constant-time and made large files quadratic.
func (f *File) Kids(n *sitter.Node) []Kid {
	f.cursor.Reset(*n)
	if !f.cursor.GotoFirstChild() {
		return nil
	}
	var out []Kid
	for {
		out = append(out, Kid{*f.cursor.Node(), f.cursor.FieldName()})
		if !f.cursor.GotoNextSibling() {
			return out
		}
	}
}

// Child returns the first child of n with the given kind.
func (f *File) Child(n *sitter.Node, kind string) *sitter.Node {
	for _, k := range f.Kids(n) {
		if k.Node.Kind() == kind {
			return &k.Node
		}
	}
	return nil
}

// StartAfter returns the start of the first child of n whose kind is not
// listed, so that signatures can skip leading decorators and comments.
func (f *File) StartAfter(n *sitter.Node, kinds ...string) uint {
	for _, k := range f.Kids(n) {
		skip := false
		for _, kind := range kinds {
			if k.Node.Kind() == kind {
				skip = true
			}
		}
		if !skip {
			return k.Node.StartByte()
		}
	}
	return n.StartByte()
}

// Render normalizes the tokens of n inside [from, to) to one line.
func (f *File) Render(n *sitter.Node, from, to uint) string {
	var toks []token
	f.collect(n, from, to, &toks)
	return f.render(toks)
}

// RenderNode is Render over the whole node.
func (f *File) RenderNode(n *sitter.Node) string { return f.Render(n, n.StartByte(), n.EndByte()) }

type token struct {
	text       string
	start, end uint
}

func (f *File) collect(n *sitter.Node, from, to uint, out *[]token) {
	s, e := n.StartByte(), n.EndByte()
	if s == e || e <= from || s >= to {
		return
	}
	kind := n.Kind()
	if f.x.skip[kind] {
		return
	}
	inside := s >= from && e <= to
	if text, ok := f.x.spec.Collapse[kind]; ok && inside && n.StartPosition().Row != n.EndPosition().Row {
		*out = append(*out, token{text, s, e})
		return
	}
	if f.x.atoms[kind] && inside && n.StartPosition().Row != n.EndPosition().Row {
		*out = append(*out, token{"…", s, e})
		return
	}
	if !f.x.atoms[kind] && n.ChildCount() > 0 {
		for i := uint(0); i < n.ChildCount(); i++ {
			if c := n.Child(i); c != nil {
				f.collect(c, from, to, out)
			}
		}
		return
	}
	if inside {
		*out = append(*out, token{f.Text(n), s, e})
	}
}

// render implements the line-break rules of J23.
func (f *File) render(toks []token) string {
	isOpen := func(t string) bool { return len(t) == 1 && strings.Contains(f.x.opens, t) }
	isClose := func(t string) bool { return len(t) == 1 && strings.Contains(f.x.closes, t) }
	kept := make([]token, 0, len(toks))
	for _, t := range toks {
		if isClose(t.text) && len(kept) > 0 {
			if last := kept[len(kept)-1]; last.text == "," && bytes.IndexByte(f.Src[last.end:t.start], '\n') >= 0 {
				kept = kept[:len(kept)-1]
			}
		}
		kept = append(kept, t)
	}
	var b strings.Builder
	for i, t := range kept {
		if i > 0 {
			prev := kept[i-1]
			if gap := f.Src[prev.end:t.start]; len(gap) > 0 {
				newline := bytes.IndexByte(gap, '\n') >= 0
				if !newline || !(isOpen(prev.text) || isClose(t.text)) {
					b.WriteByte(' ')
				}
			}
		}
		b.WriteString(t.text)
	}
	return b.String()
}
