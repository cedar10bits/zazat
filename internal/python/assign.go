package python

import (
	"unicode"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/python/pyparse"
)

func walkSuite(b *pyparse.Block, visit func(pyparse.Stmt)) {
	if b == nil {
		return
	}
	for _, s := range b.Stmts {
		if s.Kind == pyparse.Compound || s.Kind == pyparse.Stray {
			walkSuite(s.Body, visit)
		} else {
			visit(s)
		}
	}
}

func (f *source) instanceAttrs(b *pyparse.Block, container string) {
	seen := make(map[string]bool)
	var methods []*pyparse.Block
	walkSuite(b, func(s pyparse.Stmt) {
		switch s.Kind {
		case pyparse.Def:
			methods = append(methods, s.Body)
			fallthrough
		case pyparse.Class, pyparse.TypeAlias:
			seen[f.Text(s.Name)] = true
		case pyparse.Simple:
			for _, target := range s.Assignment.Targets {
				f.bind(target, pyparse.Shape{}, false, func(name pyparse.Token, _ pyparse.Shape) { seen[f.Text(name)] = true })
			}
		}
	})
	for _, method := range methods {
		walkSuite(method, func(s pyparse.Stmt) { f.assign(s, container, seen) })
	}
}

func (f *source) assign(s pyparse.Stmt, container string, seen map[string]bool) {
	a := s.Assignment
	for i, target := range a.Targets {
		f.bind(target, a.Value, seen != nil, func(t pyparse.Token, v pyparse.Shape) {
			name := f.Text(t)
			if name == "_" {
				return
			}
			if seen != nil {
				if seen[name] {
					return
				}
				seen[name] = true
			}
			var annotation string
			if i == 0 && (target.Kind == pyparse.Identifier || seen != nil && target.Kind == pyparse.Attribute && len(a.Targets) == 1) {
				annotation = f.render(a.Annotation)
			}
			sig := name
			if annotation != "" {
				sig += ": " + annotation
			}
			kind, subkind := definition.Variable, "assignment"
			if container != "" {
				kind, subkind = definition.Field, "attribute"
			} else if constantName(name) {
				kind = definition.Constant
				if len(a.Value.Tokens) > 0 {
					value := "…"
					if f.literal(v) {
						value = f.render(v.Tokens)
					}
					sig += " = " + value
				}
			}
			f.add(s, t, container, kind, subkind, sig, annotation)
		})
	}
}

func (f *source) bind(t, v pyparse.Shape, instance bool, emit func(pyparse.Token, pyparse.Shape)) {
	switch t.Kind {
	case pyparse.Identifier:
		if !instance {
			emit(t.Tokens[0], v)
		}
	case pyparse.Attribute:
		if instance && len(t.Tokens) == 3 && f.TextIs(t.Tokens[0], "self") {
			emit(t.Tokens[2], v)
		}
	case pyparse.Starred:
		f.bind(t.Elements[0], pyparse.Shape{}, instance, emit)
	case pyparse.Tuple, pyparse.List, pyparse.Paren:
		values := v.Elements
		if v.Kind != pyparse.Tuple && v.Kind != pyparse.List {
			values = nil
		}
		for _, e := range t.Elements {
			if e.Kind == pyparse.Starred {
				values = nil
			}
		}
		for _, e := range values {
			if e.Kind == pyparse.Starred {
				values = nil
			}
		}
		for i, e := range t.Elements {
			var value pyparse.Shape
			if len(values) == len(t.Elements) {
				value = values[i]
			}
			f.bind(e, value, instance, emit)
		}
	}
}

func (f *source) literal(v pyparse.Shape) bool {
	t := v.Tokens
	if len(t) == 1 {
		if v.Kind == pyparse.NumberValue {
			return true
		}
		if v.Kind == pyparse.StringValue {
			return !t[0].Interp && !f.Multiline(t[0])
		}
		return f.TextIs(t[0], "True") || f.TextIs(t[0], "False") || f.TextIs(t[0], "None")
	}
	return len(t) == 2 && t[1].Kind == pyparse.Number && (f.TextIs(t[0], "+") || f.TextIs(t[0], "-"))
}
func constantName(name string) bool {
	upper := false
	for _, r := range name {
		if unicode.IsLower(r) {
			return false
		}
		upper = upper || unicode.IsUpper(r)
	}
	return upper
}
