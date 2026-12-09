// Package golang extracts Go definitions.
package golang

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"slices"
	"sort"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/srctext"
)

type Extractor struct{ source }

func New() *Extractor { return &Extractor{} }

type sourceRange struct{ start, end token.Pos }

type entry struct {
	definition.Definition
	namePos token.Pos
}

type source struct {
	path              string
	src               []byte
	file              *token.File
	files             *token.FileSet
	tokens, collapsed []srctext.Token
	comments          []sourceRange
	entries           []entry
}

func (x *Extractor) Extract(path string, src []byte) ([]definition.Definition, error) {
	s := &x.source
	*s = source{entries: s.entries[:0], comments: s.comments[:0], tokens: s.tokens[:0], collapsed: s.collapsed[:0]}
	defer func() {
		s.path, s.src, s.file, s.files = "", nil, nil, nil
		clear(s.entries)
		if len(src) > definition.ScratchSourceLimit {
			x.source = source{}
		}
	}()
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, src, parser.ParseComments|parser.SkipObjectResolution|parser.AllErrors)
	if file == nil || !file.Package.IsValid() {
		if triviaOnly(src) {
			return nil, nil
		}
		return nil, definition.ErrSyntax
	}
	s.path, s.src, s.file, s.files = path, src, files.File(file.Package), files
	for _, group := range file.Comments {
		for _, comment := range group.List {
			start := s.file.Offset(comment.Pos())
			end := start + commentEnd(src[start:])
			s.comments = append(s.comments, sourceRange{comment.Pos(), s.file.Pos(end)})
		}
	}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			s.funcDecl(decl)
		case *ast.GenDecl:
			s.genDecl(decl)
		}
	}
	slices.SortStableFunc(s.entries, func(a, b entry) int {
		if a.StartLine != b.StartLine {
			return a.StartLine - b.StartLine
		}
		return int(a.namePos - b.namePos)
	})
	var defs []definition.Definition
	if len(s.entries) != 0 {
		defs = make([]definition.Definition, len(s.entries))
		for i, entry := range s.entries {
			defs[i] = entry.Definition
		}
	}
	if err != nil {
		return defs, definition.ErrSyntax
	}
	return defs, nil
}

func triviaOnly(src []byte) bool {
	var scan scanner.Scanner
	scan.Init(token.NewFileSet().AddFile("", -1, len(src)), src, nil, 0)
	_, tok, _ := scan.Scan()
	return tok == token.EOF && scan.ErrorCount == 0
}

// Read the comment end from the source because the scanner strips carriage returns.
func commentEnd(src []byte) int {
	if bytes.HasPrefix(src, []byte("//")) {
		if end := bytes.IndexByte(src, '\n'); end >= 0 {
			return end
		}
	} else if end := bytes.Index(src[2:], []byte("*/")); end >= 0 {
		return end + 4
	}
	return len(src)
}

func validName(name *ast.Ident) bool {
	return name != nil && name.Name != "" && name.Name != "_"
}

func (s *source) validRange(r sourceRange) bool {
	start := s.file.Pos(0)
	return r.start >= start && r.end > r.start && r.end <= start+token.Pos(len(s.src))
}

func (s *source) add(name *ast.Ident, r sourceRange, kind definition.Kind, subkind, container, sig, typ string) {
	if !validName(name) || !s.validRange(r) || name.Pos() < r.start || name.End() > r.end {
		return
	}
	// Use physical positions to ignore //line directives.
	start := s.file.PositionFor(r.start, false)
	s.entries = append(s.entries, entry{
		namePos:              name.Pos(),
		Kind:                 kind,
		Subkind:              subkind,
		Name:                 name.Name,
		Container:            container,
		ContainerInSignature: subkind == "method",
		Signature:            sig,
		DeclaredType:         typ,
		Exported:             name.IsExported(),
		Language:             "go",
		Path:                 s.path,
		StartLine:            start.Line,
		EndLine:              s.file.PositionFor(r.end-1, false).Line,
		DocStartLine:         s.docStart(r.start, start),
	})
}

func (s *source) docStart(at token.Pos, pos token.Position) int {
	i := sort.Search(len(s.comments), func(i int) bool { return s.comments[i].end > at })
	for j := i - 1; j >= 0; j-- {
		comment := s.comments[j]
		start := s.file.PositionFor(comment.start, false)
		if start.Column != pos.Column || !srctext.StartsOwnLine(s.src, start.Offset) ||
			!srctext.Blank(s.src[s.file.Offset(comment.end):pos.Offset], 1) {
			break
		}
		pos = start
	}
	return pos.Line
}

func (s *source) funcDecl(decl *ast.FuncDecl) {
	end := min(decl.End(), s.file.Pos(len(s.src)))
	headEnd := end
	if decl.Body != nil {
		headEnd = decl.Body.Pos()
	}
	kind, subkind, container := definition.Function, "function", ""
	if decl.Recv != nil {
		if len(decl.Recv.List) == 0 {
			return
		}
		name := baseType(decl.Recv.List[0].Type)
		if name == nil {
			return
		}
		kind, subkind, container = definition.Method, "method", name.Name
	}
	sig := s.render(decl, sourceRange{decl.Pos(), headEnd})
	s.add(decl.Name, sourceRange{decl.Pos(), end}, kind, subkind, container, sig, "")
}

func baseType(typ ast.Expr) *ast.Ident {
	switch typ := typ.(type) {
	case *ast.Ident:
		return typ
	case *ast.SelectorExpr:
		return typ.Sel
	case *ast.StarExpr:
		return baseType(typ.X)
	case *ast.ParenExpr:
		return baseType(typ.X)
	case *ast.IndexExpr:
		return baseType(typ.X)
	case *ast.IndexListExpr:
		return baseType(typ.X)
	}
	return nil
}

func (s *source) genDecl(decl *ast.GenDecl) {
	var constSource *ast.ValueSpec
	for _, spec := range decl.Specs {
		r := sourceRange{spec.Pos(), spec.End()}
		if !decl.Lparen.IsValid() {
			r = sourceRange{decl.Pos(), decl.End()}
		}
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			s.typeSpec(spec, r)
		case *ast.ValueSpec:
			if decl.Tok == token.CONST {
				if spec.Type != nil || len(spec.Values) != 0 {
					constSource = spec
				}
				s.constSpec(spec, constSource, r)
			} else if decl.Tok == token.VAR {
				s.varSpec(spec, r)
			}
		}
	}
}

func (s *source) typeSpec(spec *ast.TypeSpec, r sourceRange) {
	if !validName(spec.Name) || spec.Type == nil || !s.validRange(r) {
		return
	}
	subkind, headEnd := "defined_type", spec.End()
	switch typ := spec.Type.(type) {
	case *ast.StructType:
		subkind, headEnd = "struct", typ.Struct+token.Pos(len("struct"))
	case *ast.InterfaceType:
		subkind, headEnd = "interface", typ.Interface+token.Pos(len("interface"))
	}
	if spec.Assign.IsValid() {
		subkind = "type_alias"
	}
	sig := "type " + s.render(spec, sourceRange{spec.Pos(), headEnd})
	s.add(spec.Name, r, definition.Type, subkind, "", sig, "")
	switch typ := spec.Type.(type) {
	case *ast.StructType:
		s.structFields(typ.Fields, spec.Name.Name)
	case *ast.InterfaceType:
		s.interfaceMethods(typ.Methods, spec.Name.Name)
	}
}

func (s *source) structFields(fields *ast.FieldList, container string) {
	if fields == nil {
		return
	}
	for _, field := range fields.List {
		r := sourceRange{field.Pos(), field.End()}
		typ := s.renderNode(field.Type)
		if len(field.Names) == 0 {
			s.add(baseType(field.Type), r, definition.Field, "embedded_field", container, typ, typ)
		}
		for _, name := range field.Names {
			s.add(name, r, definition.Field, "field", container, name.Name+" "+typ, typ)
		}
	}
}

func (s *source) interfaceMethods(methods *ast.FieldList, container string) {
	if methods == nil {
		return
	}
	for _, field := range methods.List {
		if _, ok := field.Type.(*ast.FuncType); !ok {
			continue
		}
		for _, name := range field.Names {
			s.add(name, sourceRange{field.Pos(), field.End()}, definition.Method, "interface_method", container, s.renderNode(field), "")
		}
	}
}

func (s *source) constSpec(spec, valueSource *ast.ValueSpec, r sourceRange) {
	var typ string
	var values []ast.Expr
	if valueSource != nil {
		typ = s.renderNode(valueSource.Type)
		values = valueSource.Values
	}
	for i, name := range spec.Names {
		sig := declarationSignature("const", name.Name, typ)
		if len(values) != 0 {
			value := "…"
			if len(values) == len(spec.Names) && s.isLiteral(values[i]) {
				value = s.renderNode(values[i])
			}
			sig += " = " + value
		}
		s.add(name, r, definition.Constant, "const", "", sig, typ)
	}
}

func (s *source) varSpec(spec *ast.ValueSpec, r sourceRange) {
	typ := s.renderNode(spec.Type)
	for _, name := range spec.Names {
		sig := declarationSignature("var", name.Name, typ)
		s.add(name, r, definition.Variable, "var", "", sig, typ)
	}
}

func declarationSignature(keyword, name, typ string) string {
	sig := keyword + " " + name
	if typ != "" {
		sig += " " + typ
	}
	return sig
}

func (s *source) isLiteral(expr ast.Expr) bool {
	switch expr := expr.(type) {
	case *ast.BasicLit:
		switch expr.Kind {
		case token.INT, token.FLOAT, token.IMAG, token.CHAR:
			return true
		case token.STRING:
			r := sourceRange{expr.Pos(), expr.End()}
			return s.validRange(r) && !bytes.ContainsRune(s.src[s.file.Offset(r.start):s.file.Offset(r.end)], '\n')
		}
	case *ast.Ident:
		return expr.Name == "true" || expr.Name == "false" || expr.Name == "nil"
	case *ast.UnaryExpr:
		lit, ok := expr.X.(*ast.BasicLit)
		return ok && (expr.Op == token.ADD || expr.Op == token.SUB) &&
			(lit.Kind == token.INT || lit.Kind == token.FLOAT || lit.Kind == token.IMAG)
	}
	return false
}
