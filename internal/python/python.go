// Package python extracts Python definitions.
package python

import (
	"bytes"
	_ "embed"
	"sort"
	"strings"
	"unicode"

	sitter "github.com/tree-sitter/go-tree-sitter"
	tspy "github.com/tree-sitter/tree-sitter-python/bindings/go"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/extract"
)

//go:embed python.scm
var queryText string

var spec = &extract.Spec{
	Language:   "python",
	Grammar:    tspy.Language(),
	Query:      queryText,
	Atoms:      []string{"string"},
	Skip:       []string{"comment", "line_continuation"},
	Brackets:   "()[]",
	Docstrings: docstrings,
	NewHooks:   func(f *extract.File) extract.Hooks { return &hooks{f: f} },
}

func New() (*extract.Extractor, error) { return extract.New(spec) }

type hooks struct {
	f         *extract.File
	allDone   bool
	allKnown  bool
	allowList map[string]bool
}

func (h *hooks) Define(m *extract.Match) []extract.Def {
	switch m.Node.Kind() {
	case "function_definition":
		return h.function(m)
	case "class_definition":
		return h.class(m)
	case "type_alias_statement":
		return []extract.Def{h.def(m, m.Name, definition.Type, "type_alias", h.f.RenderNode(m.Node))}
	case "assignment":
		return h.assignment(m, false)
	}
	return nil
}

func (h *hooks) def(m *extract.Match, name *sitter.Node, kind definition.Kind, subkind, sig string) extract.Def {
	return extract.Def{Name: name, Kind: kind, Subkind: subkind, Signature: sig, Exported: h.exported(m.Container, h.f.Text(name))}
}

// head implements J33 for def and class.
func (h *hooks) head(n *sitter.Node) string {
	to := n.EndByte()
	if body := n.ChildByFieldName("body"); body != nil {
		to = body.StartByte()
		for _, k := range h.f.Kids(n) {
			if k.Node.Kind() == ":" && k.Node.StartByte() < body.StartByte() {
				to = k.Node.StartByte()
			}
		}
	}
	return h.f.Render(n, n.StartByte(), to)
}

func (h *hooks) function(m *extract.Match) []extract.Def {
	if m.Container == "" {
		return []extract.Def{h.def(m, m.Name, definition.Function, "function", h.head(m.Node))}
	}
	return []extract.Def{h.def(m, m.Name, definition.Method, h.methodSubkind(m), h.head(m.Node))}
}

func (h *hooks) methodSubkind(m *extract.Match) string {
	if len(m.Wrappers) == 0 {
		return "method"
	}
	for _, k := range h.f.Kids(&m.Wrappers[0]) {
		if k.Node.Kind() != "decorator" || k.Node.NamedChildCount() == 0 {
			continue
		}
		expr := k.Node.NamedChild(0)
		switch text := h.f.Text(expr); {
		case text == "staticmethod":
			return "staticmethod"
		case text == "classmethod":
			return "classmethod"
		case text == "property", text == "cached_property", text == "functools.cached_property":
			return "property"
		case expr.Kind() == "attribute":
			if attr := expr.ChildByFieldName("attribute"); attr != nil {
				switch h.f.Text(attr) {
				case "setter", "getter", "deleter":
					return "property"
				}
			}
		}
	}
	return "method"
}

type binding struct {
	name  *sitter.Node
	value *sitter.Node
}

func (h *hooks) class(m *extract.Match) []extract.Def {
	out := []extract.Def{h.def(m, m.Name, definition.Type, "class", h.head(m.Node))}
	className := h.f.Text(m.Name)
	if m.Name.IsMissing() || className == "" || className == "_" {
		return out
	}
	container := className
	if m.Container != "" {
		container = m.Container + "." + className
	}

	seen := make(map[string]bool)
	var methods []*sitter.Node
	h.walkSuite(m.Node.ChildByFieldName("body"), func(n *sitter.Node) {
		switch n.Kind() {
		case "function_definition":
			methods = append(methods, n)
			fallthrough
		case "class_definition":
			if name := n.ChildByFieldName("name"); name != nil {
				seen[h.f.Text(name)] = true
			}
		case "type_alias_statement":
			if left := n.ChildByFieldName("left"); left != nil {
				name := left.NamedChild(0)
				if name != nil && name.Kind() == "generic_type" {
					name = name.NamedChild(0)
				}
				if name != nil && name.Kind() == "identifier" {
					seen[h.f.Text(name)] = true
				}
			}
		case "assignment":
			targets, _ := assignmentParts(n)
			var binds []binding
			for _, target := range targets {
				h.bind(target, nil, false, &binds)
			}
			for _, b := range binds {
				seen[h.f.Text(b.name)] = true
			}
		}
	})
	for _, method := range methods {
		h.walkSuite(method.ChildByFieldName("body"), func(n *sitter.Node) {
			if n.Kind() != "assignment" {
				return
			}
			for _, d := range h.assignment(&extract.Match{Node: n, Container: container}, true) {
				name := h.f.Text(d.Name)
				if seen[name] {
					continue
				}
				seen[name] = true
				d.Container, d.Range = container, n
				out = append(out, d)
			}
		})
	}
	return out
}

func (h *hooks) walkSuite(n *sitter.Node, visit func(*sitter.Node)) {
	if n == nil {
		return
	}
	switch n.Kind() {
	case "block", "if_statement", "elif_clause", "else_clause", "for_statement",
		"while_statement", "try_statement", "except_clause", "finally_clause",
		"with_statement", "match_statement", "case_clause":
		for _, k := range h.f.Kids(n) {
			h.walkSuite(&k.Node, visit)
		}
	case "expression_statement":
		for _, k := range h.f.Kids(n) {
			if k.Node.Kind() == "assignment" {
				visit(&k.Node)
			}
		}
	case "decorated_definition":
		h.walkSuite(n.ChildByFieldName("definition"), visit)
	case "class_definition", "function_definition", "type_alias_statement":
		visit(n)
	}
}

func assignmentParts(n *sitter.Node) ([]*sitter.Node, *sitter.Node) {
	var targets []*sitter.Node
	for cur := n; ; {
		if left := cur.ChildByFieldName("left"); left != nil {
			targets = append(targets, left)
		}
		right := cur.ChildByFieldName("right")
		if right != nil && right.Kind() == "assignment" {
			cur = right
			continue
		}
		return targets, right
	}
}

// assignment implements J31-J34.
func (h *hooks) assignment(m *extract.Match, instance bool) []extract.Def {
	targets, value := assignmentParts(m.Node)
	var typeText string
	if t := m.Node.ChildByFieldName("type"); t != nil {
		typeText = h.f.RenderNode(t)
	}
	var binds []binding
	for _, t := range targets {
		h.bind(t, value, instance, &binds)
	}
	var out []extract.Def
	for _, b := range binds {
		name := h.f.Text(b.name)
		declType := ""
		if b.name == targets[0] || (instance && len(targets) == 1 && targets[0].Kind() == "attribute") {
			declType = typeText
		}
		sig := name
		if declType != "" {
			sig += ": " + declType
		}
		kind, subkind := definition.Variable, "assignment"
		switch {
		case m.Container != "":
			kind, subkind = definition.Field, "attribute"
		case constantName(name):
			kind = definition.Constant
			if value != nil {
				if b.value != nil && h.literal(b.value) {
					sig += " = " + h.f.RenderNode(b.value)
				} else {
					sig += " = …"
				}
			}
		}
		d := h.def(m, b.name, kind, subkind, sig)
		d.DeclaredType = declType
		out = append(out, d)
	}
	return out
}

func (h *hooks) bind(target, value *sitter.Node, instance bool, out *[]binding) {
	switch target.Kind() {
	case "identifier":
		if !instance {
			*out = append(*out, binding{target, value})
		}
	case "attribute":
		if !instance {
			return
		}
		object := target.ChildByFieldName("object")
		attr := target.ChildByFieldName("attribute")
		if object != nil && object.Kind() == "identifier" && h.f.Text(object) == "self" &&
			attr != nil && attr.Kind() == "identifier" {
			*out = append(*out, binding{attr, value})
		}
	case "list_splat_pattern":
		for _, k := range h.f.Kids(target) {
			if k.Node.IsNamed() {
				h.bind(&k.Node, nil, instance, out)
			}
		}
	case "pattern_list", "tuple_pattern", "list_pattern":
		elems := h.named(target)
		var values []*sitter.Node
		if value != nil {
			switch value.Kind() {
			case "expression_list", "tuple", "list":
				values = h.named(value)
			}
		}
		for _, e := range elems {
			if e.Kind() == "list_splat_pattern" {
				values = nil
			}
		}
		for i, e := range elems {
			var v *sitter.Node
			if len(values) == len(elems) {
				v = values[i]
			}
			h.bind(e, v, instance, out)
		}
	}
}

func (h *hooks) named(n *sitter.Node) []*sitter.Node {
	var out []*sitter.Node
	for _, k := range h.f.Kids(n) {
		if k.Node.IsNamed() && k.Node.Kind() != "comment" {
			out = append(out, &k.Node)
		}
	}
	return out
}

// constantName implements J32.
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

// literal implements J34.
func (h *hooks) literal(n *sitter.Node) bool {
	switch n.Kind() {
	case "integer", "float", "true", "false", "none":
		return true
	case "string":
		_, ok := h.stringValue(n)
		return ok && n.StartPosition().Row == n.EndPosition().Row
	case "unary_operator":
		arg := n.ChildByFieldName("argument")
		op := n.ChildByFieldName("operator")
		if arg == nil || op == nil {
			return false
		}
		if t := h.f.Text(op); t != "-" && t != "+" {
			return false
		}
		return arg.Kind() == "integer" || arg.Kind() == "float"
	}
	return false
}

func (h *hooks) stringValue(n *sitter.Node) (string, bool) {
	var b strings.Builder
	for _, k := range h.f.Kids(n) {
		switch k.Node.Kind() {
		case "interpolation":
			return "", false
		case "string_content":
			b.WriteString(h.f.Text(&k.Node))
		}
	}
	return b.String(), true
}

// exported implements J35.
func (h *hooks) exported(container, name string) bool {
	if container == "" {
		h.loadAll()
		if h.allKnown {
			return h.allowList[name]
		}
	}
	if !strings.HasPrefix(name, "_") {
		return true
	}
	return len(name) > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__")
}

func (h *hooks) loadAll() {
	if h.allDone {
		return
	}
	h.allDone = true
	type op struct {
		node sitter.Node
		add  bool
	}
	var ops []op
	for _, n := range h.f.Aux("all.set") {
		ops = append(ops, op{n, false})
	}
	for _, n := range h.f.Aux("all.add") {
		ops = append(ops, op{n, true})
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].node.StartByte() < ops[j].node.StartByte() })
	for _, o := range ops {
		names, ok := h.stringList(&o.node)
		if !ok {
			h.allKnown, h.allowList = false, nil
			return
		}
		if !o.add || h.allowList == nil {
			h.allowList = map[string]bool{}
		}
		h.allKnown = true
		for _, n := range names {
			h.allowList[n] = true
		}
	}
}

func (h *hooks) stringList(n *sitter.Node) ([]string, bool) {
	if n.Kind() != "list" && n.Kind() != "tuple" {
		return nil, false
	}
	var out []string
	for _, e := range h.named(n) {
		if e.Kind() != "string" {
			return nil, false
		}
		s, ok := h.stringValue(e)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// docstrings implements J37.
func docstrings(f *extract.File) []definition.LineRange {
	var ranges []definition.LineRange
	for _, block := range f.Aux("docstring.block") {
		var stmt *sitter.Node
		for _, k := range f.Kids(&block) {
			if k.Node.IsNamed() && k.Node.Kind() != "comment" {
				n := k.Node
				stmt = &n
				break
			}
		}
		if stmt == nil || stmt.Kind() != "expression_statement" || stmt.NamedChildCount() != 1 {
			continue
		}
		expr := stmt.NamedChild(0)
		if len(bytes.TrimSpace(f.Src[expr.EndByte():stmt.EndByte()])) != 0 {
			continue
		}
		var stringsNodes []*sitter.Node
		switch expr.Kind() {
		case "string":
			stringsNodes = append(stringsNodes, expr)
		case "concatenated_string":
			for _, k := range f.Kids(expr) {
				if k.Node.Kind() == "string" {
					n := k.Node
					stringsNodes = append(stringsNodes, &n)
				}
			}
		default:
			continue
		}
		if len(stringsNodes) == 0 {
			continue
		}
		summary := -1
		valid := true
		for _, n := range stringsNodes {
			text := f.Text(n)
			q := strings.IndexAny(text, "\"'")
			if q < 0 || strings.Trim(text[:q], "rRuU") != "" {
				valid = false
				break
			}
			quote := text[q : q+1]
			if strings.HasPrefix(text[q:], quote+quote+quote) {
				quote += quote + quote
			}
			if !strings.HasSuffix(text, quote) || len(text) < q+2*len(quote) {
				valid = false
				break
			}
			content := text[q+len(quote) : len(text)-len(quote)]
			if summary < 0 {
				if !strings.ContainsAny(text[:q], "rR") {
					content = strings.ReplaceAll(content, "\\\n", " \n")
					content = strings.ReplaceAll(content, "\\\r\n", " \r\n")
				}
				if i := strings.IndexFunc(content, func(r rune) bool { return !unicode.IsSpace(r) }); i >= 0 {
					summary = int(n.StartPosition().Row) + 1 + strings.Count(text[:q+len(quote)+i], "\n")
				}
			}
		}
		if !valid || summary < 0 {
			continue
		}
		last := stringsNodes[len(stringsNodes)-1]
		end := int(last.EndPosition().Row) + 1
		lineEnd := int(last.EndByte())
		for lineEnd < len(f.Src) && f.Src[lineEnd] != '\n' {
			lineEnd++
		}
		if len(bytes.TrimSpace(f.Src[last.EndByte():lineEnd])) != 0 {
			end--
		}
		if start := summary + 1; end-start+1 >= 2 {
			ranges = append(ranges, definition.LineRange{Start: start, End: end})
		}
	}
	return ranges
}
