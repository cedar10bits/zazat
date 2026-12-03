// Package golang extracts Go definitions.
package golang

import (
	_ "embed"
	"unicode"
	"unicode/utf8"

	sitter "github.com/tree-sitter/go-tree-sitter"
	tsgo "github.com/tree-sitter/tree-sitter-go/bindings/go"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/extract"
)

//go:embed go.scm
var queryText string

var spec = &extract.Spec{
	Language: "go",
	Grammar:  tsgo.Language(),
	Query:    queryText,
	Atoms:    []string{"interpreted_string_literal", "raw_string_literal", "rune_literal"},
	Skip:     []string{"comment", "\n"},
	Collapse: map[string]string{"struct_type": "struct{…}", "interface_type": "interface{…}"},
	Brackets: "()[]",
	NewHooks: func(f *extract.File) extract.Hooks {
		return &hooks{f: f, grouped: map[uintptr]bool{}, constSources: map[uintptr]map[uintptr]*sitter.Node{}}
	},
}

func New() (*extract.Extractor, error) { return extract.New(spec) }

type hooks struct {
	f            *extract.File
	grouped      map[uintptr]bool
	constSources map[uintptr]map[uintptr]*sitter.Node
}

func exported(name string) bool {
	first, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(first)
}

func (h *hooks) def(name *sitter.Node, kind definition.Kind, subkind, sig, declType string, rng *sitter.Node) extract.Def {
	return extract.Def{Name: name, Kind: kind, Subkind: subkind, Signature: sig, DeclaredType: declType, Exported: exported(h.f.Text(name)), Range: rng}
}

func (h *hooks) Define(m *extract.Match) []extract.Def {
	n := m.Node
	switch n.Kind() {
	case "function_declaration":
		return []extract.Def{h.def(m.Name, definition.Function, "function", h.head(n), "", nil)}
	case "method_declaration":
		return h.method(m)
	case "type_spec", "type_alias":
		return h.typeSpec(m)
	case "field_declaration":
		return h.field(n)
	case "method_elem":
		return []extract.Def{h.def(m.Name, definition.Method, "interface_method", h.f.RenderNode(n), "", nil)}
	case "const_spec":
		return h.constSpec(m)
	case "var_spec":
		return h.varSpec(m)
	}
	return nil
}

func (h *hooks) head(n *sitter.Node) string {
	to := n.EndByte()
	if body := n.ChildByFieldName("body"); body != nil {
		to = body.StartByte()
	}
	return h.f.Render(n, n.StartByte(), to)
}

// method implements J15.
func (h *hooks) method(m *extract.Match) []extract.Def {
	recv := m.Node.ChildByFieldName("receiver")
	if recv == nil {
		return nil
	}
	param := h.f.Child(recv, "parameter_declaration")
	if param == nil {
		return nil
	}
	t := param.ChildByFieldName("type")
	if t == nil {
		return nil
	}
	container := h.baseTypeName(t)
	if container == "" {
		return nil
	}
	d := h.def(m.Name, definition.Method, "method", h.head(m.Node), "", nil)
	d.Container = container
	d.ContainerInSignature = true
	return []extract.Def{d}
}

func (h *hooks) baseTypeName(n *sitter.Node) string {
	switch n.Kind() {
	case "type_identifier":
		return h.f.Text(n)
	case "qualified_type":
		if name := n.ChildByFieldName("name"); name != nil {
			return h.f.Text(name)
		}
	case "generic_type":
		if t := n.ChildByFieldName("type"); t != nil {
			return h.baseTypeName(t)
		}
	case "pointer_type", "parenthesized_type":
		if n.NamedChildCount() > 0 {
			return h.baseTypeName(n.NamedChild(0))
		}
	}
	return ""
}

// rangeOf implements the Go part of J16.
func (h *hooks) rangeOf(m *extract.Match) *sitter.Node {
	decl, ok := m.Captures["decl"]
	if !ok {
		return m.Node
	}
	grouped, ok := h.grouped[decl.Id()]
	if !ok {
		for _, k := range h.f.Kids(&decl) {
			if kind := k.Node.Kind(); kind == "(" || kind == "var_spec_list" {
				grouped = true
			}
		}
		h.grouped[decl.Id()] = grouped
	}
	if grouped {
		return m.Node
	}
	return &decl
}

func (h *hooks) typeSpec(m *extract.Match) []extract.Def {
	spec := m.Node
	typ := spec.ChildByFieldName("type")
	if typ == nil {
		return nil
	}
	subkind := "defined_type"
	to := spec.EndByte()
	switch {
	case spec.Kind() == "type_alias":
		subkind = "type_alias"
	case typ.Kind() == "struct_type":
		subkind = "struct"
	case typ.Kind() == "interface_type":
		subkind = "interface"
	}
	if (typ.Kind() == "struct_type" || typ.Kind() == "interface_type") && typ.ChildCount() > 0 {
		to = typ.Child(0).EndByte()
	}
	sig := "type " + h.f.Render(spec, spec.StartByte(), to)
	return []extract.Def{h.def(m.Name, definition.Type, subkind, sig, "", h.rangeOf(m))}
}

func (h *hooks) names(n *sitter.Node) []*sitter.Node {
	var out []*sitter.Node
	for _, k := range h.f.Kids(n) {
		if k.Field == "name" && k.Node.IsNamed() {
			out = append(out, &k.Node)
		}
	}
	return out
}

func (h *hooks) field(f *sitter.Node) []extract.Def {
	typ := f.ChildByFieldName("type")
	if typ == nil {
		return nil
	}
	names := h.names(f)
	if len(names) == 0 {
		return h.embedded(f, typ)
	}
	typeText := h.f.RenderNode(typ)
	var out []extract.Def
	for _, n := range names {
		out = append(out, h.def(n, definition.Field, "field", h.f.Text(n)+" "+typeText, typeText, nil))
	}
	return out
}

// embedded implements J7.
func (h *hooks) embedded(f, typ *sitter.Node) []extract.Def {
	if h.baseTypeName(typ) == "" {
		return nil
	}
	sig := h.f.Render(f, f.StartByte(), typ.EndByte())
	name := typ
	for name.Kind() == "generic_type" {
		t := name.ChildByFieldName("type")
		if t == nil {
			break
		}
		name = t
	}
	if name.Kind() == "qualified_type" {
		if n := name.ChildByFieldName("name"); n != nil {
			name = n
		}
	}
	return []extract.Def{h.def(name, definition.Field, "embedded_field", sig, sig, nil)}
}

// constSource implements J10: the spec whose type and values apply to spec,
// i.e. itself or the nearest preceding spec with a type or value.
func (h *hooks) constSource(m *extract.Match) *sitter.Node {
	decl, ok := m.Captures["decl"]
	if !ok {
		return m.Node
	}
	sources, ok := h.constSources[decl.Id()]
	if !ok {
		sources = map[uintptr]*sitter.Node{}
		var last *sitter.Node
		for _, k := range h.f.Kids(&decl) {
			if k.Node.Kind() != "const_spec" {
				continue
			}
			if k.Node.ChildByFieldName("type") != nil || k.Node.ChildByFieldName("value") != nil {
				last = &k.Node
			}
			sources[k.Node.Id()] = last
		}
		h.constSources[decl.Id()] = sources
	}
	return sources[m.Node.Id()]
}

func (h *hooks) constSpec(m *extract.Match) []extract.Def {
	names := h.names(m.Node)
	source := h.constSource(m)
	var typeText string
	var values []*sitter.Node
	hasValue := false
	if source != nil {
		if t := source.ChildByFieldName("type"); t != nil {
			typeText = h.f.RenderNode(t)
		}
		if v := source.ChildByFieldName("value"); v != nil {
			hasValue = true
			for _, k := range h.f.Kids(v) {
				if k.Node.IsNamed() && k.Node.Kind() != "comment" {
					values = append(values, &k.Node)
				}
			}
		}
	}
	rng := h.rangeOf(m)
	var out []extract.Def
	for i, n := range names {
		sig := "const " + h.f.Text(n)
		if typeText != "" {
			sig += " " + typeText
		}
		if hasValue {
			if len(values) == len(names) && isLiteral(h.f, values[i]) {
				sig += " = " + h.f.RenderNode(values[i])
			} else {
				sig += " = …"
			}
		}
		out = append(out, h.def(n, definition.Constant, "const", sig, typeText, rng))
	}
	return out
}

func (h *hooks) varSpec(m *extract.Match) []extract.Def {
	var typeText string
	if t := m.Node.ChildByFieldName("type"); t != nil {
		typeText = h.f.RenderNode(t)
	}
	rng := h.rangeOf(m)
	var out []extract.Def
	for _, n := range h.names(m.Node) {
		sig := "var " + h.f.Text(n)
		if typeText != "" {
			sig += " " + typeText
		}
		out = append(out, h.def(n, definition.Variable, "var", sig, typeText, rng))
	}
	return out
}

// isLiteral implements J11.
func isLiteral(f *extract.File, n *sitter.Node) bool {
	switch n.Kind() {
	case "int_literal", "float_literal", "imaginary_literal", "rune_literal", "true", "false", "nil":
		return true
	case "interpreted_string_literal", "raw_string_literal":
		return n.StartPosition().Row == n.EndPosition().Row
	case "unary_expression":
		op, operand := n.ChildByFieldName("operator"), n.ChildByFieldName("operand")
		if op == nil || operand == nil {
			return false
		}
		if t := f.Text(op); t != "-" && t != "+" {
			return false
		}
		switch operand.Kind() {
		case "int_literal", "float_literal", "imaginary_literal":
			return true
		}
	}
	return false
}
