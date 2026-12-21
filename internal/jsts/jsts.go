// Package jsts extracts JavaScript and TypeScript definitions.
package jsts

import (
	"bytes"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/srctext"
)

type Extractor struct {
	kind     parser.ScriptKind
	language string
	scanner  *scanner.Scanner
	source   source
}

func NewTypeScript() *Extractor {
	return &Extractor{kind: parser.TS, language: "typescript", scanner: scanner.New()}
}
func NewTSX() *Extractor {
	return &Extractor{kind: parser.TSX, language: "typescript", scanner: scanner.New()}
}
func NewJavaScript() *Extractor {
	return &Extractor{kind: parser.JS, language: "javascript", scanner: scanner.New()}
}

type entry struct {
	def      definition.Definition
	nameByte int
}

type source struct {
	x           *Extractor
	path, text  string
	src         []byte
	lines       []int
	exportNames map[string]bool
	entries     []entry
	tokens      []srctext.Token
}

func (x *Extractor) Extract(path string, src []byte) (defs []definition.Definition, err error) {
	size := len(src)
	f := &x.source
	*f = source{x: x, lines: f.lines[:0], entries: f.entries[:0], tokens: f.tokens[:0]}
	defer func() {
		f.path, f.text, f.src, f.exportNames = "", "", nil, nil
		clear(f.entries)
		if size > definition.ScratchSourceLimit {
			x.source = source{}
		}
		if failure := recover(); failure != nil {
			defs, err = nil, fmt.Errorf("parse failed: %v", failure)
		}
	}()
	// tsc recognizes a shebang only at byte zero.
	src = bytes.TrimPrefix(src, []byte("\uFEFF"))
	f.path, f.text, f.src = path, string(src), src
	f.lines = append(f.lines, 0)
	sf := parser.Parse(path, f.text, x.kind)
	for i, c := range src {
		if c == '\n' {
			f.lines = append(f.lines, i+1)
		}
	}
	x.scanner.SetText(f.text)
	defer x.scanner.SetText("")
	f.readExports(sf)
	for _, n := range sf.Statements.Nodes {
		f.walk(n)
	}
	slices.SortStableFunc(f.entries, func(a, b entry) int {
		if a.def.StartLine != b.def.StartLine {
			return a.def.StartLine - b.def.StartLine
		}
		return a.nameByte - b.nameByte
	})
	defs = make([]definition.Definition, len(f.entries))
	for i, en := range f.entries {
		defs[i] = en.def
		if en.def.Container == "" && f.exportNames[en.def.Name] {
			defs[i].Exported = true
		}
	}
	if f.hasSyntaxError(sf.Diagnostics()) {
		err = definition.ErrSyntax
	}
	return defs, err
}

func kindOf(n *ast.Node) ast.Kind {
	if n == nil {
		return ast.KindUnknown
	}
	return n.Kind
}

func reparsed(n *ast.Node) bool { return n != nil && n.Flags&ast.NodeFlagsReparsed != 0 }

func (f *source) start(n *ast.Node) int {
	if n.Kind == ast.KindJsxText {
		return n.Pos()
	}
	return scanner.SkipTrivia(f.text, n.Pos())
}

func (f *source) name(n *ast.Node) string {
	switch kindOf(n) {
	case ast.KindIdentifier, ast.KindPrivateIdentifier:
		if from := f.start(n); from < n.End() {
			return f.text[from:n.End()]
		}
	}
	return ""
}

func (f *source) readExports(sf *ast.SourceFile) {
	f.exportNames = map[string]bool{}
	add := func(n *ast.Node) {
		if kindOf(n) == ast.KindIdentifier {
			f.exportNames[f.name(n)] = true
		}
	}
	for _, n := range sf.Statements.Nodes {
		switch n.Kind {
		case ast.KindExportAssignment:
			add(n.Expression())
		case ast.KindExportDeclaration:
			export := n.AsExportDeclaration()
			if export.ModuleSpecifier == nil && kindOf(export.ExportClause) == ast.KindNamedExports {
				for _, spec := range export.ExportClause.AsNamedExports().Elements.Nodes {
					name := spec.AsExportSpecifier().PropertyName
					if name == nil {
						name = spec.Name()
					}
					add(name)
				}
			}
		}
	}
}

func hasModifier(n *ast.Node, kinds ...ast.Kind) bool {
	for _, m := range n.ModifierNodes() {
		if reparsed(m) {
			continue
		}
		if slices.Contains(kinds, m.Kind) {
			return true
		}
	}
	return false
}

func (f *source) exported(n *ast.Node, name, container string) bool {
	if container == "" {
		return hasModifier(n, ast.KindExportKeyword)
	}
	if strings.HasPrefix(name, "#") {
		return false
	}
	for _, m := range n.ModifierNodes() {
		if reparsed(m) {
			continue
		}
		switch m.Kind {
		case ast.KindPublicKeyword:
			return true
		case ast.KindPrivateKeyword, ast.KindProtectedKeyword:
			return false
		}
	}
	return true
}

func (f *source) line(pos int) int {
	return sort.Search(len(f.lines), func(i int) bool { return f.lines[i] > pos })
}

func (f *source) docStart(n *ast.Node, start, line int) int {
	var comments [][2]int
	for c := range scanner.LeadingComments(f.text, n.Pos()) {
		if c.End() <= start {
			comments = append(comments, [2]int{c.Pos(), c.End()})
		}
	}
	for _, comment := range slices.Backward(comments) {
		row := f.line(comment[0])
		if !srctext.Blank(f.src[comment[1]:start], 1) ||
			!srctext.StartsOwnLine(f.src, comment[0]) ||
			comment[0]-f.lines[row-1] != start-f.lines[line-1] {
			break
		}
		start, line = comment[0], row
	}
	return line
}

func (f *source) emit(rng *ast.Node, at int, name, container string, kind definition.Kind, subkind, signature, declaredType string) *definition.Definition {
	if name == "" || name == "_" {
		return nil
	}
	start := f.start(rng)
	first, last := f.line(start), f.line(rng.End())
	if last > first && rng.End() == f.lines[last-1] {
		last--
	}
	f.entries = append(f.entries, entry{definition.Definition{
		Name: name, Container: container, Kind: kind, Subkind: subkind,
		Signature: signature, DeclaredType: declaredType, Exported: f.exported(rng, name, container),
		Language: f.x.language, Path: f.path, StartLine: first, EndLine: max(first, last),
		DocStartLine: f.docStart(rng, start, first),
	}, at})
	return &f.entries[len(f.entries)-1].def
}

func (f *source) named(n, name *ast.Node, container string, kind definition.Kind, subkind, signature, declaredType string) {
	if text := f.name(name); text != "" {
		f.emit(n, f.start(name), text, container, kind, subkind, signature, declaredType)
	}
}

func (f *source) walk(n *ast.Node) {
	if reparsed(n) {
		return
	}
	switch n.Kind {
	case ast.KindFunctionDeclaration:
		subkind := "function_signature"
		if n.Body() != nil {
			subkind = "function"
		}
		f.named(n, n.Name(), "", definition.Function, subkind, f.render(n, f.topFrom(n), f.headEnd(n)), "")
	case ast.KindClassDeclaration, ast.KindInterfaceDeclaration, ast.KindEnumDeclaration:
		f.aggregate(n)
	case ast.KindTypeAliasDeclaration:
		f.named(n, n.Name(), "", definition.Type, "type_alias", f.render(n, f.topFrom(n), f.trimSep(n)), "")
	case ast.KindVariableStatement:
		f.variables(n)
	case ast.KindBinaryExpression:
		f.assignment(n)
		for child := range n.IterChildren() {
			f.walk(child)
		}
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindMethodDeclaration,
		ast.KindConstructor, ast.KindGetAccessor, ast.KindSetAccessor, ast.KindClassStaticBlockDeclaration,
		ast.KindClassExpression, ast.KindVariableDeclarationList:
	default:
		for child := range n.IterChildren() {
			f.walk(child)
		}
	}
}

func (f *source) aggregate(n *ast.Node) {
	name := f.name(n.Name())
	if name == "" || name == "_" {
		return
	}
	subkind := "class"
	switch n.Kind {
	case ast.KindInterfaceDeclaration:
		subkind = "interface"
	case ast.KindEnumDeclaration:
		subkind = "enum"
	}
	f.named(n, n.Name(), "", definition.Type, subkind, f.render(n, f.topFrom(n), f.aggregateEnd(n)), "")
	f.aggregateMembers(n, name)
}

func (f *source) aggregateEnd(n *ast.Node) int {
	end := n.End()
	if members := n.MemberList(); members != nil {
		end = members.Pos()
		if end > 0 && f.text[end-1] == '{' {
			end--
		}
	}
	return end
}

func (f *source) aggregateMembers(n *ast.Node, name string) {
	for _, member := range n.Members() {
		if !reparsed(member) {
			f.member(member, name)
		}
	}
}

func functionKind(n *ast.Node) string {
	switch kindOf(n) {
	case ast.KindArrowFunction:
		return "arrow_function"
	case ast.KindFunctionExpression:
		return "function_expression"
	}
	return ""
}

func (f *source) variables(stmt *ast.Node) {
	list := stmt.AsVariableStatement().DeclarationList
	kind, keyword, subkind := definition.Variable, "var", "var"
	switch list.Flags & ast.NodeFlagsBlockScoped {
	case ast.NodeFlagsLet:
		keyword, subkind = "let", "let"
	case ast.NodeFlagsConst:
		kind, keyword, subkind = definition.Constant, "const", "const"
	case ast.NodeFlagsUsing:
		kind, keyword, subkind = definition.Constant, "using", "using"
	case ast.NodeFlagsAwaitUsing:
		kind, keyword, subkind = definition.Constant, "await using", "await_using"
	}
	for _, n := range list.AsVariableDeclarationList().Declarations.Nodes {
		if reparsed(n) {
			continue
		}
		f.variableExport(n)
		value := unwrap(n.Initializer())
		if name := f.name(n.Name()); name != "" {
			at := f.start(n.Name())
			if fn := functionKind(value); keyword == "const" && fn != "" {
				f.emit(stmt, at, name, "", definition.Function, fn, keyword+" "+f.render(n, f.start(n), f.headEnd(value)), "")
				continue
			}
			t := f.declaredType(n)
			sig := keyword + " " + name
			if t != "" {
				sig += ": " + t
			}
			if kind == definition.Constant {
				sig += f.valueSignature(value)
			}
			f.emit(stmt, at, name, "", kind, subkind, sig, t)
			continue
		}
		f.bindings(n.Name(), func(b *ast.Node) {
			name := f.name(b)
			sig := keyword + " " + name
			if kind == definition.Constant {
				sig += " = …"
			}
			f.emit(stmt, f.start(b), name, "", kind, subkind, sig, "")
		})
	}
}

func (f *source) bindings(n *ast.Node, emit func(*ast.Node)) {
	switch kindOf(n) {
	case ast.KindIdentifier:
		emit(n)
	case ast.KindBindingElement:
		f.bindings(n.Name(), emit)
	case ast.KindObjectBindingPattern, ast.KindArrayBindingPattern:
		for child := range n.IterChildren() {
			f.bindings(child, emit)
		}
	}
}

func (f *source) member(n *ast.Node, container string) {
	from := f.memberFrom(n)
	switch n.Kind {
	case ast.KindConstructor:
		at := f.constructorStart(n, from)
		if at >= n.End() || f.text[at] == '\'' || f.text[at] == '"' {
			return
		}
		subkind := "method_signature"
		if n.Body() != nil {
			subkind = "constructor"
		}
		f.emit(n, at, "constructor", container, definition.Method, subkind, f.render(n, from, f.headEnd(n)), "")
		if n.Body() != nil {
			for _, p := range n.Parameters() {
				if !reparsed(p) && p.AsParameterDeclaration().DotDotDotToken == nil && hasModifier(p, ast.KindPublicKeyword, ast.KindPrivateKeyword, ast.KindProtectedKeyword, ast.KindReadonlyKeyword, ast.KindOverrideKeyword) {
					f.named(p, p.Name(), container, definition.Field, "parameter_property", f.render(p, f.memberFrom(p), f.beforeValue(p)), f.declaredType(p))
				}
			}
		}
	case ast.KindMethodDeclaration, ast.KindMethodSignature, ast.KindGetAccessor, ast.KindSetAccessor:
		subkind := "method_signature"
		if n.Body() != nil {
			switch {
			case f.name(n.Name()) == "constructor":
				subkind = "constructor"
			case n.Kind == ast.KindGetAccessor:
				subkind = "getter"
			case n.Kind == ast.KindSetAccessor:
				subkind = "setter"
			default:
				subkind = "method"
			}
		}
		f.named(n, n.Name(), container, definition.Method, subkind, f.render(n, from, f.headEnd(n)), "")
	case ast.KindPropertyDeclaration:
		value := unwrap(n.Initializer())
		fn := functionKind(value)
		generator := kindOf(value) == ast.KindFunctionExpression && value.AsFunctionExpression().AsteriskToken != nil
		if fn != "" && !generator && !hasModifier(n, ast.KindAccessorKeyword) {
			f.named(n, n.Name(), container, definition.Method, fn, f.render(n, from, f.headEnd(value)), "")
		} else {
			f.named(n, n.Name(), container, definition.Field, "field", f.render(n, from, f.beforeValue(n)), f.declaredType(n))
		}
	case ast.KindPropertySignature:
		f.named(n, n.Name(), container, definition.Field, "property_signature", f.render(n, from, f.trimSep(n)), f.declaredType(n))
	case ast.KindEnumMember:
		if kindOf(n.Name()) == ast.KindIdentifier {
			f.named(n, n.Name(), container, definition.Constant, "enum_member", f.name(n.Name())+f.valueSignature(n.Initializer()), "")
		}
	}
}

func (f *source) constructorStart(n *ast.Node, from int) int {
	for _, mod := range n.ModifierNodes() {
		if !reparsed(mod) {
			from = mod.End()
		}
	}
	return scanner.SkipTrivia(f.text, from)
}
