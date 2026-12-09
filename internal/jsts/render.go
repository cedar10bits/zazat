package jsts

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"

	"github.com/cedar10bits/zazat/internal/srctext"
)

func unwrap(n *ast.Node) *ast.Node {
	for (kindOf(n) == ast.KindAsExpression || kindOf(n) == ast.KindSatisfiesExpression) && reparsed(n.Type()) {
		n = n.Expression()
	}
	return n
}

func (f *source) topFrom(n *ast.Node) int {
	from := f.start(n)
	for _, mod := range n.ModifierNodes() {
		if reparsed(mod) {
			continue
		}
		switch mod.Kind {
		case ast.KindDecorator, ast.KindExportKeyword, ast.KindDefaultKeyword, ast.KindDeclareKeyword:
			from = mod.End()
		default:
			return from
		}
	}
	return from
}

func (f *source) memberFrom(n *ast.Node) int {
	from := f.start(n)
	for _, mod := range n.ModifierNodes() {
		if reparsed(mod) {
			continue
		}
		if mod.Kind != ast.KindDecorator {
			break
		}
		from = mod.End()
	}
	return from
}

func (f *source) trimSep(n *ast.Node) int {
	end := n.End()
	if end > n.Pos() && (f.text[end-1] == ';' || f.text[end-1] == ',') {
		return end - 1
	}
	return end
}

func (f *source) headEnd(n *ast.Node) int {
	if body := n.Body(); body != nil {
		return f.start(body)
	}
	return f.trimSep(n)
}

func (f *source) beforeValue(n *ast.Node) int {
	if value := unwrap(n.Initializer()); value != nil && value.Pos() > 0 && f.text[value.Pos()-1] == '=' {
		return value.Pos() - 1
	}
	return f.trimSep(n)
}

func (f *source) declaredType(n *ast.Node) string {
	if t := n.Type(); t != nil && !reparsed(t) {
		return f.render(t, f.start(t), t.End())
	}
	return ""
}

func (f *source) valueSignature(n *ast.Node) string {
	if n == nil {
		return ""
	}
	if f.literal(n) {
		return " = " + f.render(n, f.start(n), n.End())
	}
	return " = …"
}

func (f *source) literal(n *ast.Node) bool {
	switch n.Kind {
	case ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword, ast.KindRegularExpressionLiteral:
		return true
	case ast.KindIdentifier:
		return f.name(n) == "undefined"
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return f.line(f.start(n)) == f.line(n.End())
	case ast.KindPrefixUnaryExpression:
		op := n.AsPrefixUnaryExpression()
		return (op.Operator == ast.KindPlusToken || op.Operator == ast.KindMinusToken) &&
			(op.Operand.Kind == ast.KindNumericLiteral || op.Operand.Kind == ast.KindBigIntLiteral)
	}
	return false
}

func (f *source) render(n *ast.Node, from, to int) string {
	if from >= to {
		return ""
	}
	f.tokens = f.tokens[:0]
	defer func() { clear(f.tokens) }()
	f.collect(n, from, to, &f.tokens)
	slices.SortStableFunc(f.tokens, func(a, b srctext.Token) int { return a.Start - b.Start })
	kept := f.tokens[:0]
	for _, t := range f.tokens {
		if len(kept) == 0 || kept[len(kept)-1].End <= t.Start {
			kept = append(kept, t)
		}
	}
	return srctext.Join(f.src, kept, "()[]<>")
}

func (f *source) collect(n *ast.Node, from, to int, out *[]srctext.Token) {
	if reparsed(n) {
		return
	}
	n = unwrap(n)
	start, end := f.start(n), n.End()
	if start >= end || end <= from || start >= to {
		return
	}
	if start >= from && end <= to {
		multiline := strings.ContainsAny(f.text[start:end], "\r\n")
		var atom string
		switch n.Kind {
		case ast.KindJsxText:
			atom = f.text[start:end]
			if multiline {
				if strings.TrimSpace(atom) == "" {
					return
				}
				atom = "…"
			}
		case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateExpression,
			ast.KindTemplateLiteralType, ast.KindRegularExpressionLiteral:
			atom = f.text[start:end]
			if multiline {
				atom = "…"
			}
		case ast.KindTypeLiteral, ast.KindMappedType:
			if multiline {
				atom = "{…}"
			}
		}
		if atom != "" {
			*out = append(*out, srctext.Token{Text: atom, Start: start, End: end})
			return
		}
	}
	cursor := start
	hasChildren := false
	for child := range n.IterChildren() {
		if reparsed(child) || child.End() <= child.Pos() {
			continue
		}
		hasChildren = true
		childStart := f.start(child)
		f.gap(max(cursor, from), min(childStart, to), out)
		f.collect(child, from, to, out)
		cursor = max(cursor, child.End())
		if cursor >= to {
			return
		}
	}
	if hasChildren {
		f.gap(max(cursor, from), min(end, to), out)
	} else if start >= from && end <= to && !strings.ContainsAny(f.text[start:end], "\r\n") {
		*out = append(*out, srctext.Token{Text: f.text[start:end], Start: start, End: end})
	} else {
		f.gap(max(start, from), min(end, to), out)
	}
}

func (f *source) gap(from, to int, out *[]srctext.Token) {
	if from >= to || scanner.SkipTrivia(f.text, from) >= to {
		return
	}
	s := f.x.scanner
	s.ResetPos(from)
	for s.Scan() != ast.KindEndOfFile && s.TokenStart() < to {
		start, end := s.TokenStart(), min(s.TokenEnd(), to)
		*out = append(*out, srctext.Token{Text: f.text[start:end], Start: start, End: end})
	}
}
