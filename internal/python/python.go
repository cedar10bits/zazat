// Package python extracts Python definitions.
package python

import (
	"bytes"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/python/pyparse"
	"github.com/cedar10bits/zazat/internal/srctext"
)

type Extractor struct {
	parser pyparse.Parser
	source source
}

func New() *Extractor { return &Extractor{} }

type entry struct {
	def      definition.Definition
	nameByte int
}

type source struct {
	*pyparse.File
	path       string
	all        map[string]bool
	entries    []entry
	tokens     []srctext.Token
	docstrings []definition.LineRange
}

func (x *Extractor) Extract(path string, src []byte) (defs []definition.Definition, err error) {
	f := &x.source
	*f = source{path: path, entries: f.entries[:0], tokens: f.tokens[:0]}
	defer func() {
		f.File, f.path, f.all, f.docstrings = nil, "", nil, nil
		clear(f.entries)
		if len(src) > definition.ScratchSourceLimit {
			x.source = source{}
			x.parser = pyparse.Parser{}
		} else {
			x.parser.Release()
		}
		if failure := recover(); failure != nil {
			defs, err = nil, fmt.Errorf("parse failed: %v", failure)
		}
	}()
	file, err := x.parser.Parse(bytes.TrimPrefix(src, []byte("\uFEFF")))
	if err != nil {
		return nil, err
	}
	f.File = file
	f.loadAll()
	f.collectDocstrings(&f.Root)
	f.walk(&f.Root, "")
	slices.SortStableFunc(f.entries, func(a, b entry) int {
		if a.def.StartLine != b.def.StartLine {
			return a.def.StartLine - b.def.StartLine
		}
		return a.nameByte - b.nameByte
	})
	defs = make([]definition.Definition, len(f.entries))
	for i, e := range f.entries {
		defs[i] = e.def
		a := sort.Search(len(f.docstrings), func(j int) bool { return f.docstrings[j].Start > e.def.StartLine })
		b := sort.Search(len(f.docstrings), func(j int) bool { return f.docstrings[j].End > e.def.EndLine })
		if a < b {
			defs[i].Docstrings = f.docstrings[a:b:b]
		}
	}
	if f.Malformed {
		err = definition.ErrSyntax
	}
	return defs, err
}

func (f *source) add(s pyparse.Stmt, name pyparse.Token, container string, kind definition.Kind, subkind, sig, annotation string) {
	text := f.Text(name)
	if text == "" || text == "_" {
		return
	}
	start, doc := f.headLines(s.Start)
	f.entries = append(f.entries, entry{definition.Definition{
		Name: text, Container: container, Kind: kind, Subkind: subkind, Signature: sig, DeclaredType: annotation,
		Exported: f.exported(container, text), Language: "python", Path: f.path,
		StartLine: start, EndLine: f.Line(s.End - 1), DocStartLine: doc,
	}, name.Start()})
}

func (f *source) headLines(at int) (int, int) {
	start := f.Line(at)
	column := f.Column(at)
	i := sort.Search(len(f.Comments), func(i int) bool { return f.Comments[i].End() > at })
	for i > 0 {
		c := f.Comments[i-1]
		if f.Column(c.Start()) != column || !srctext.StartsOwnLine(f.Source, c.Start()) || !srctext.Blank(f.Source[c.End():at], 1) {
			break
		}
		at = c.Start()
		i--
	}
	return start, f.Line(at)
}

func (f *source) render(ts []pyparse.Token) string {
	f.tokens = slices.Grow(f.tokens[:0], len(ts))
	defer func() { clear(f.tokens) }()
	for _, t := range ts {
		text := "…"
		if !f.Multiline(t) {
			text = f.Text(t)
		}
		f.tokens = append(f.tokens, srctext.Token{Text: text, Start: t.Start(), End: t.End()})
	}
	return srctext.Join(f.Source, f.tokens, "()[]")
}

func (f *source) walk(b *pyparse.Block, container string) {
	if b == nil {
		return
	}
	for _, s := range b.Stmts {
		switch s.Kind {
		case pyparse.Def:
			kind, subkind := definition.Function, "function"
			if container != "" {
				kind, subkind = definition.Method, f.methodSubkind(s)
			}
			f.add(s, s.Name, container, kind, subkind, f.render(s.Tokens[:s.Colon]), "")
		case pyparse.Class:
			f.add(s, s.Name, container, definition.Type, "class", f.render(s.Tokens[:s.Colon]), "")
			name := f.Text(s.Name)
			if name != "" && name != "_" {
				if container != "" {
					name = container + "." + name
				}
				f.instanceAttrs(s.Body, name)
				f.walk(s.Body, name)
			}
		case pyparse.TypeAlias:
			f.add(s, s.Name, container, definition.Type, "type_alias", f.render(s.Tokens), "")
		case pyparse.Compound, pyparse.Stray:
			f.walk(s.Body, container)
		case pyparse.Simple:
			f.assign(s, container, nil)
		}
	}
}

func (f *source) methodSubkind(s pyparse.Stmt) string {
	for _, d := range s.Decorators {
		if len(d) < 2 {
			continue
		}
		switch string(f.Source[d[1].Start():d[len(d)-1].End()]) {
		case "staticmethod":
			return "staticmethod"
		case "classmethod":
			return "classmethod"
		case "property", "cached_property", "functools.cached_property":
			return "property"
		}
		if len(d) > 3 && f.TextIs(d[len(d)-2], ".") {
			switch d := d[len(d)-1]; {
			case f.TextIs(d, "setter"), f.TextIs(d, "getter"), f.TextIs(d, "deleter"):
				if d.Kind == pyparse.Name {
					return "property"
				}
			}
		}
	}
	return "method"
}

func (f *source) exported(container, name string) bool {
	if container == "" && f.all != nil {
		return f.all[name]
	}
	return !strings.HasPrefix(name, "_") || len(name) > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__")
}

func (f *source) loadAll() {
	for _, s := range f.Root.Stmts {
		a := s.Assignment
		if !a.Add && (len(a.Targets) == 0 || a.Targets[0].Kind != pyparse.Identifier || !f.TextIs(a.Targets[0].Tokens[0], "__all__") || len(a.Value.Tokens) == 0) {
			continue
		}
		v := a.Value
		if len(a.Targets) > 1 || v.Kind != pyparse.List && (v.Kind != pyparse.Tuple || len(v.Tokens) == 0 || !f.TextIs(v.Tokens[0], "(") || !f.TextIs(v.Tokens[len(v.Tokens)-1], ")")) {
			f.all = nil
			return
		}
		if !a.Add || f.all == nil {
			f.all = make(map[string]bool)
		}
		for _, e := range v.Elements {
			if e.Kind != pyparse.StringValue || e.Tokens[0].Interp {
				f.all = nil
				return
			}
			_, value, _ := stringParts(f.Text(e.Tokens[0]))
			f.all[value] = true
		}
	}
}
