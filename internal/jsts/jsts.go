// Package jsts extracts TypeScript and JavaScript definitions.
package jsts

import (
	_ "embed"
	"strings"
	"unsafe"

	sitter "github.com/tree-sitter/go-tree-sitter"
	tsjs "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	tsts "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/extract"
)

var (
	//go:embed typescript.scm
	typescriptQuery string
	//go:embed javascript.scm
	javascriptQuery string
)

func newSpec(language string, grammar unsafe.Pointer, query string, collapse map[string]string) *extract.Spec {
	return &extract.Spec{
		Language: language,
		Grammar:  grammar,
		Query:    query,
		Atoms:    []string{"string", "template_string", "regex"},
		Skip:     []string{"comment", "html_comment"},
		Collapse: collapse,
		Brackets: "()[]<>",
		NewHooks: func(f *extract.File) extract.Hooks { return &hooks{f: f} },
	}
}

var (
	typescriptCollapse = map[string]string{"object_type": "{…}", "template_literal_type": "…"}
	typescriptSpec     = newSpec("typescript", tsts.LanguageTypescript(), typescriptQuery, typescriptCollapse)
	tsxSpec            = newSpec("typescript", tsts.LanguageTSX(), typescriptQuery, typescriptCollapse)
	javascriptSpec     = newSpec("javascript", tsjs.Language(), javascriptQuery, nil)
)

// NewTypeScript handles .ts, .mts and .cts; .tsx needs NewTSX because each
// grammar rejects the other's syntax (JSX versus `<T>x` casts).
func NewTypeScript() (*extract.Extractor, error) { return extract.New(typescriptSpec) }

func NewTSX() (*extract.Extractor, error) { return extract.New(tsxSpec) }

func NewJavaScript() (*extract.Extractor, error) { return extract.New(javascriptSpec) }

type hooks struct {
	f           *extract.File
	exportNames map[string]bool
}

func (h *hooks) Define(m *extract.Match) []extract.Def {
	n := m.Node
	switch n.Kind() {
	case "function_declaration", "generator_function_declaration":
		return h.one(m, definition.Function, "function", h.head(n), "")
	case "function_signature":
		return h.one(m, definition.Function, "function_signature", h.f.Render(n, n.StartByte(), h.beforeSemicolon(n)), "")
	case "variable_declarator":
		return h.declarator(m)
	case "class_declaration", "abstract_class_declaration":
		return h.one(m, definition.Type, "class", h.head(n), "")
	case "interface_declaration":
		return h.one(m, definition.Type, "interface", h.head(n), "")
	case "enum_declaration":
		return h.one(m, definition.Type, "enum", h.head(n), "")
	case "type_alias_declaration":
		return h.one(m, definition.Type, "type_alias", h.f.Render(n, n.StartByte(), h.beforeSemicolon(n)), "")
	case "method_definition":
		return h.one(m, definition.Method, h.methodSubkind(n), h.head(n), "")
	case "method_signature", "abstract_method_signature":
		return h.one(m, definition.Method, "method_signature", h.f.Render(n, n.StartByte(), h.beforeSemicolon(n)), "")
	case "public_field_definition", "field_definition":
		return h.field(m)
	case "required_parameter", "optional_parameter":
		return h.parameterProperty(m)
	case "property_signature":
		return h.one(m, definition.Field, "property_signature", h.f.RenderNode(n), h.declaredType(n))
	case "property_identifier":
		return h.one(m, definition.Constant, "enum_member", h.f.Text(n), "")
	case "enum_assignment":
		return h.enumAssignment(m)
	}
	return nil
}

func (h *hooks) one(m *extract.Match, kind definition.Kind, subkind, sig, declType string) []extract.Def {
	return []extract.Def{h.def(m, m.Name, kind, subkind, sig, declType)}
}

func (h *hooks) def(m *extract.Match, name *sitter.Node, kind definition.Kind, subkind, sig, declType string) extract.Def {
	return extract.Def{Name: name, Kind: kind, Subkind: subkind, Signature: sig, DeclaredType: declType, Exported: h.exported(m, name)}
}

// head implements J42 for declarations with a body.
func (h *hooks) head(n *sitter.Node) string {
	to := n.EndByte()
	if body := n.ChildByFieldName("body"); body != nil {
		to = body.StartByte()
	}
	return h.f.Render(n, h.f.StartAfter(n, "decorator", "comment"), to)
}

func (h *hooks) beforeSemicolon(n *sitter.Node) uint {
	kids := h.f.Kids(n)
	if len(kids) > 0 && kids[len(kids)-1].Node.Kind() == ";" {
		return kids[len(kids)-1].Node.StartByte()
	}
	return n.EndByte()
}

func (h *hooks) methodSubkind(n *sitter.Node) string {
	if name := n.ChildByFieldName("name"); name != nil && h.f.Text(name) == "constructor" {
		return "constructor"
	}
	for _, k := range h.f.Kids(n) {
		switch k.Node.Kind() {
		case "get":
			return "getter"
		case "set":
			return "setter"
		}
	}
	return "method"
}

func functionSubkind(value *sitter.Node) string {
	if value.Kind() == "arrow_function" {
		return "arrow_function"
	}
	return "function_expression"
}

// declarator implements J41.
func (h *hooks) declarator(m *extract.Match) []extract.Def {
	n := m.Node
	keyword := "var"
	if len(m.Wrappers) > 0 {
		if k := m.Wrappers[0].ChildByFieldName("kind"); k != nil {
			keyword = h.f.Text(k)
		}
	}
	value := n.ChildByFieldName("value")
	if m.Kind == definition.Function {
		body := value.ChildByFieldName("body")
		to := value.EndByte()
		if body != nil {
			to = body.StartByte()
		}
		return h.one(m, definition.Function, functionSubkind(value), keyword+" "+h.f.Render(n, n.StartByte(), to), "")
	}
	kind := definition.Variable
	if keyword == "const" {
		kind = definition.Constant
	}
	name := n.ChildByFieldName("name")
	if name == nil {
		return nil
	}
	if name.Kind() != "identifier" {
		var out []extract.Def
		for _, b := range h.bindings(name, nil) {
			sig := keyword + " " + h.f.Text(b)
			if kind == definition.Constant {
				sig += " = …"
			}
			out = append(out, h.def(m, b, kind, keyword, sig, ""))
		}
		return out
	}
	declType := h.declaredType(n)
	sig := keyword + " " + h.f.Text(name)
	if declType != "" {
		sig += ": " + declType
	}
	if kind == definition.Constant && value != nil {
		if h.literal(value) {
			sig += " = " + h.f.RenderNode(value)
		} else {
			sig += " = …"
		}
	}
	return []extract.Def{h.def(m, name, kind, keyword, sig, declType)}
}

func (h *hooks) bindings(n *sitter.Node, out []*sitter.Node) []*sitter.Node {
	switch n.Kind() {
	case "identifier", "shorthand_property_identifier_pattern":
		return append(out, n)
	case "pair_pattern":
		if v := n.ChildByFieldName("value"); v != nil {
			return h.bindings(v, out)
		}
	case "assignment_pattern", "object_assignment_pattern":
		if l := n.ChildByFieldName("left"); l != nil {
			return h.bindings(l, out)
		}
	case "object_pattern", "array_pattern", "rest_pattern":
		for _, k := range h.f.Kids(n) {
			if k.Node.IsNamed() {
				out = h.bindings(&k.Node, out)
			}
		}
	}
	return out
}

func (h *hooks) declaredType(n *sitter.Node) string {
	t := n.ChildByFieldName("type")
	if t == nil || t.Kind() != "type_annotation" {
		return ""
	}
	for _, k := range h.f.Kids(t) {
		if k.Node.IsNamed() {
			return h.f.Render(t, k.Node.StartByte(), t.EndByte())
		}
	}
	return ""
}

func (h *hooks) beforeValue(n *sitter.Node) uint {
	for _, k := range h.f.Kids(n) {
		if k.Node.Kind() == "=" {
			return k.Node.StartByte()
		}
	}
	return n.EndByte()
}

func (h *hooks) field(m *extract.Match) []extract.Def {
	n := m.Node
	from := h.f.StartAfter(n, "decorator", "comment")
	if m.Kind == definition.Method {
		value := n.ChildByFieldName("value")
		to := value.EndByte()
		if body := value.ChildByFieldName("body"); body != nil {
			to = body.StartByte()
		}
		return h.one(m, definition.Method, functionSubkind(value), h.f.Render(n, from, to), "")
	}
	return h.one(m, definition.Field, "field", h.f.Render(n, from, h.beforeValue(n)), h.declaredType(n))
}

func (h *hooks) parameterProperty(m *extract.Match) []extract.Def {
	n := m.Node
	property := false
	for _, k := range h.f.Kids(n) {
		switch k.Node.Kind() {
		case "accessibility_modifier", "readonly", "override_modifier":
			property = true
		}
	}
	if !property {
		return nil
	}
	return h.one(m, definition.Field, "parameter_property", h.f.Render(n, h.f.StartAfter(n, "decorator", "comment"), h.beforeValue(n)), h.declaredType(n))
}

func (h *hooks) enumAssignment(m *extract.Match) []extract.Def {
	sig := h.f.Text(m.Name)
	if v := m.Node.ChildByFieldName("value"); v != nil {
		if h.literal(v) {
			sig += " = " + h.f.RenderNode(v)
		} else {
			sig += " = …"
		}
	}
	return h.one(m, definition.Constant, "enum_member", sig, "")
}

// literal implements J43.
func (h *hooks) literal(n *sitter.Node) bool {
	switch n.Kind() {
	case "number", "true", "false", "null", "undefined", "regex":
		return true
	case "string":
		return n.StartPosition().Row == n.EndPosition().Row
	case "template_string":
		return n.StartPosition().Row == n.EndPosition().Row && h.f.Child(n, "template_substitution") == nil
	case "unary_expression":
		op, arg := n.ChildByFieldName("operator"), n.ChildByFieldName("argument")
		if op == nil || arg == nil {
			return false
		}
		if t := h.f.Text(op); t != "-" && t != "+" {
			return false
		}
		return arg.Kind() == "number"
	}
	return false
}

// exported implements J45.
func (h *hooks) exported(m *extract.Match, name *sitter.Node) bool {
	for _, w := range m.Wrappers {
		if w.Kind() == "export_statement" {
			return true
		}
	}
	text := h.f.Text(name)
	if m.Container == "" {
		if h.exportNames == nil {
			h.exportNames = map[string]bool{}
			for _, n := range h.f.Aux("export.name") {
				h.exportNames[h.f.Text(&n)] = true
			}
		}
		return h.exportNames[text]
	}
	if strings.HasPrefix(text, "#") {
		return false
	}
	if mod := h.f.Child(m.Node, "accessibility_modifier"); mod != nil {
		switch h.f.Text(mod) {
		case "private", "protected":
			return false
		}
	}
	return true
}
