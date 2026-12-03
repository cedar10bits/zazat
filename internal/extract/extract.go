// Package extract is the query-driven extractor shared by every language: a
// language supplies a tree-sitter query and small hooks for its procedural rules.
package extract

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unsafe"

	sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/cedar10bits/zazat/internal/definition"
)

// Spec describes one grammar. Atoms are node kinds rendered as one token,
// Skip are node kinds dropped from signatures, Collapse replaces a node kind
// spanning several lines with fixed text, and Brackets lists open/close
// pairs ("()[]") for the line-break rules of signature rendering.
// Docstrings optionally returns 1-based inclusive, non-overlapping ranges;
// Extract calls it after the match loop, with Aux populated, and sorts its results.
type Spec struct {
	Language   string
	Grammar    unsafe.Pointer
	Query      string
	Atoms      []string
	Skip       []string
	Collapse   map[string]string
	Brackets   string
	Docstrings func(f *File) []definition.LineRange
	NewHooks   func(f *File) Hooks
}

// Hooks turns one captured definition into zero or more definitions.
type Hooks interface {
	Define(m *Match) []Def
}

// Match is one @definition.<kind> capture. Wrappers are the @outer nodes
// that enclose it, innermost first; Captures holds the other named captures
// of its pattern; Container is the qualified name of the enclosing type.
type Match struct {
	Kind      definition.Kind
	Node      *sitter.Node
	Name      *sitter.Node
	Wrappers  []sitter.Node
	Captures  map[string]sitter.Node
	Container string
}

// Def is a definition produced by a hook. A nil Range means the outermost
// wrapper (or the match node); an empty Container means Match.Container.
type Def struct {
	Name                 *sitter.Node
	Kind                 definition.Kind
	Subkind              string
	Signature            string
	DeclaredType         string
	Container            string
	ContainerInSignature bool
	Exported             bool
	Range                *sitter.Node
}

type role int

const (
	roleOther role = iota
	roleDefinition
	roleName
	roleInner
	roleOuter
	roleLocal
	roleComment
	roleLeading
	roleIgnored
)

// Extractor owns tree-sitter objects that must not be shared between
// goroutines; create one per worker and Close it when done.
type Extractor struct {
	spec     *Spec
	parser   *sitter.Parser
	query    *sitter.Query
	cursor   *sitter.QueryCursor
	names    []string
	roles    []role
	kinds    []definition.Kind
	atoms    map[string]bool
	skip     map[string]bool
	opens    string
	closes   string
	language string
}

func New(spec *Spec) (*Extractor, error) {
	lang := sitter.NewLanguage(spec.Grammar)
	query, qerr := sitter.NewQuery(lang, spec.Query)
	if qerr != nil {
		return nil, fmt.Errorf("%s query: %s", spec.Language, qerr.Message)
	}
	e := &Extractor{spec: spec, query: query, names: query.CaptureNames(), atoms: set(spec.Atoms), skip: set(spec.Skip), language: spec.Language}
	for i := 0; i+1 < len(spec.Brackets); i += 2 {
		e.opens += spec.Brackets[i : i+1]
		e.closes += spec.Brackets[i+1 : i+2]
	}
	e.roles = make([]role, len(e.names))
	e.kinds = make([]definition.Kind, len(e.names))
	for i, n := range e.names {
		switch {
		case strings.HasPrefix(n, "definition."):
			k, err := definition.ParseKind(strings.TrimPrefix(n, "definition."))
			if err != nil || k == definition.Heading {
				query.Close()
				return nil, fmt.Errorf("%s query: invalid capture @%s", spec.Language, n)
			}
			e.roles[i], e.kinds[i] = roleDefinition, k
		case n == "name":
			e.roles[i] = roleName
		case n == "inner":
			e.roles[i] = roleInner
		case n == "outer":
			e.roles[i] = roleOuter
		case n == "local":
			e.roles[i] = roleLocal
		case n == "comment":
			e.roles[i] = roleComment
		case n == "leading":
			e.roles[i] = roleLeading
		case strings.HasPrefix(n, "_"):
			e.roles[i] = roleIgnored
		case n == "definition":
			query.Close()
			return nil, fmt.Errorf("%s query: invalid capture @%s", spec.Language, n)
		}
	}
	parser := sitter.NewParser()
	if err := parser.SetLanguage(lang); err != nil {
		parser.Close()
		query.Close()
		return nil, err
	}
	e.parser = parser
	e.cursor = sitter.NewQueryCursor()
	return e, nil
}

func set(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func (e *Extractor) Close() {
	e.cursor.Close()
	e.query.Close()
	e.parser.Close()
}

type candidate struct {
	kind     definition.Kind
	node     sitter.Node
	name     *sitter.Node
	captures map[string]sitter.Node
	pattern  uint
}

type span struct {
	start, end uint
	cand       *candidate
}

type entry struct {
	def      definition.Definition
	nameByte uint
}

func (e *Extractor) Extract(path string, src []byte) ([]definition.Definition, error) {
	tree := e.parser.Parse(src, nil)
	if tree == nil {
		return nil, errors.New("parse failed")
	}
	defer tree.Close()
	root := tree.RootNode()
	tc := root.Walk()
	defer tc.Close()
	f := &File{Src: src, x: e, cursor: tc, aux: map[string][]sitter.Node{}}

	cands := map[uintptr]*candidate{}
	var order []uintptr
	outer := map[uintptr]sitter.Node{}
	var locals []span
	var comments, leading []sitter.Node
	seen := map[uintptr]bool{}

	matches := e.cursor.Matches(e.query, root, src)
	for m := matches.Next(); m != nil; m = matches.Next() {
		var def, name, in, out *sitter.Node
		var kind definition.Kind
		var others []sitter.QueryCapture
		for _, c := range m.Captures {
			n := c.Node
			switch e.roles[c.Index] {
			case roleDefinition:
				def, kind = &n, e.kinds[c.Index]
			case roleName:
				name = &n
			case roleInner:
				in = &n
			case roleOuter:
				out = &n
			case roleLocal:
				locals = append(locals, span{start: n.StartByte(), end: n.EndByte()})
			case roleComment:
				if !seen[n.Id()] {
					seen[n.Id()] = true
					comments = append(comments, n)
				}
			case roleLeading:
				if !seen[n.Id()] {
					seen[n.Id()] = true
					leading = append(leading, n)
				}
			case roleOther:
				others = append(others, sitter.QueryCapture{Node: n, Index: c.Index})
			}
		}
		if in != nil && out != nil {
			if _, ok := outer[in.Id()]; !ok {
				outer[in.Id()] = *out
			}
		}
		if def == nil {
			for _, c := range others {
				name := e.names[c.Index]
				f.aux[name] = append(f.aux[name], c.Node)
			}
			continue
		}
		if prev, ok := cands[def.Id()]; ok && prev.pattern <= m.PatternIndex {
			continue
		}
		c := &candidate{kind: kind, node: *def, name: name, pattern: m.PatternIndex}
		if len(others) > 0 {
			c.captures = make(map[string]sitter.Node, len(others))
			for _, o := range others {
				c.captures[e.names[o.Index]] = o.Node
			}
		}
		if _, ok := cands[def.Id()]; !ok {
			order = append(order, def.Id())
		}
		cands[def.Id()] = c
	}

	events := locals
	for _, id := range order {
		c := cands[id]
		events = append(events, span{start: c.node.StartByte(), end: c.node.EndByte(), cand: c})
	}
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.start != b.start {
			return a.start < b.start
		}
		if a.end != b.end {
			return a.end > b.end
		}
		return a.cand == nil && b.cand != nil
	})
	sortByStart(comments)
	sortByStart(leading)
	f.comments, f.leading = comments, leading

	var docstrings []definition.LineRange
	if e.spec.Docstrings != nil {
		docstrings = e.spec.Docstrings(f)
		sort.Slice(docstrings, func(i, j int) bool { return docstrings[i].Start < docstrings[j].Start })
	}
	hooks := e.spec.NewHooks(f)
	type frame struct {
		end   uint
		local bool
		name  string
		dead  bool
	}
	var stack []frame
	openLocals := 0
	var entries []entry
	for _, ev := range events {
		for len(stack) > 0 && stack[len(stack)-1].end <= ev.start {
			if stack[len(stack)-1].local {
				openLocals--
			}
			stack = stack[:len(stack)-1]
		}
		if ev.cand == nil {
			stack = append(stack, frame{end: ev.end, local: true})
			openLocals++
			continue
		}
		if openLocals > 0 {
			continue
		}
		c := ev.cand
		var container string
		dead := false
		for _, s := range slices.Backward(stack) {
			if !s.local {
				container, dead = s.name, s.dead
				break
			}
		}
		typeName := ""
		if !dead {
			m := &Match{Kind: c.kind, Node: &c.node, Name: c.name, Captures: c.captures, Container: container}
			for cur := c.node; ; {
				o, ok := outer[cur.Id()]
				if !ok {
					break
				}
				m.Wrappers = append(m.Wrappers, o)
				cur = o
			}
			for _, d := range hooks.Define(m) {
				en, ok := f.entry(m, d, path)
				if !ok {
					continue
				}
				entries = append(entries, en)
				if d.Kind == definition.Type && typeName == "" {
					typeName = en.def.QualifiedName()
				}
			}
		}
		if c.kind == definition.Type {
			stack = append(stack, frame{end: ev.end, name: typeName, dead: typeName == ""})
		}
	}

	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.def.StartLine != b.def.StartLine {
			return a.def.StartLine < b.def.StartLine
		}
		return a.nameByte < b.nameByte
	})
	defs := make([]definition.Definition, len(entries))
	for i, en := range entries {
		defs[i] = en.def
		a := sort.Search(len(docstrings), func(j int) bool { return docstrings[j].Start > en.def.StartLine })
		b := sort.Search(len(docstrings), func(j int) bool { return docstrings[j].End > en.def.EndLine })
		if a < b {
			defs[i].Docstrings = docstrings[a:b:b]
		}
	}
	if root.HasError() {
		return defs, definition.ErrSyntax
	}
	return defs, nil
}

func sortByStart(ns []sitter.Node) {
	sort.Slice(ns, func(i, j int) bool { return ns[i].StartByte() < ns[j].StartByte() })
}

func (f *File) entry(m *Match, d Def, path string) (entry, bool) {
	if d.Name == nil || d.Name.IsMissing() {
		return entry{}, false
	}
	name := f.Text(d.Name)
	if name == "" || name == "_" {
		return entry{}, false
	}
	container := d.Container
	if container == "" {
		container = m.Container
	}
	rng := d.Range
	if rng == nil {
		rng = m.Node
		if len(m.Wrappers) > 0 {
			rng = &m.Wrappers[len(m.Wrappers)-1]
		}
	}
	startRow, docRow := f.headRow(rng)
	endPos := rng.EndPosition()
	endRow := endPos.Row
	if endPos.Column == 0 && endRow > rng.StartPosition().Row {
		endRow--
	}
	return entry{
		def: definition.Definition{
			Kind:                 d.Kind,
			Subkind:              d.Subkind,
			Name:                 name,
			Container:            container,
			ContainerInSignature: d.ContainerInSignature,
			Signature:            d.Signature,
			DeclaredType:         d.DeclaredType,
			Exported:             d.Exported,
			Language:             f.x.language,
			Path:                 path,
			StartLine:            int(startRow) + 1,
			EndLine:              int(endRow) + 1,
			DocStartLine:         int(docRow) + 1,
		},
		nameByte: d.Name.StartByte(),
	}, true
}

// headRow implements J16.
func (f *File) headRow(rng *sitter.Node) (declRow, docRow uint) {
	start, pos := rng.StartByte(), rng.StartPosition()
	declRow = pos.Row
	for {
		c := preceding(f.comments, start)
		l := preceding(f.leading, start)
		switch {
		case l != nil && (c == nil || l.EndByte() > c.EndByte()):
			if !blank(f.Src[l.EndByte():start], -1) {
				return declRow, pos.Row
			}
			start, pos = l.StartByte(), l.StartPosition()
			declRow = pos.Row
		case c != nil:
			if !blank(f.Src[c.EndByte():start], 1) || !startsOwnLine(f.Src, c.StartByte()) || c.StartPosition().Column != pos.Column {
				return declRow, pos.Row
			}
			start, pos = c.StartByte(), c.StartPosition()
		default:
			return declRow, pos.Row
		}
	}
}

func preceding(ns []sitter.Node, at uint) *sitter.Node {
	i := sort.Search(len(ns), func(i int) bool { return ns[i].EndByte() > at })
	if i == 0 {
		return nil
	}
	return &ns[i-1]
}

// blank reports whether gap holds only whitespace with at most maxBreaks
// line breaks (no limit when negative).
func blank(gap []byte, maxBreaks int) bool {
	breaks := 0
	for _, b := range gap {
		switch b {
		case '\n':
			breaks++
		case ' ', '\t', '\r', '\f':
		default:
			return false
		}
	}
	return maxBreaks < 0 || breaks <= maxBreaks
}

func startsOwnLine(src []byte, at uint) bool {
	for i := int(at) - 1; i >= 0; i-- {
		switch src[i] {
		case '\n':
			return true
		case ' ', '\t':
		default:
			return false
		}
	}
	return true
}
