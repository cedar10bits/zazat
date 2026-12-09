package golang

import (
	"bytes"
	"go/ast"
	"go/scanner"
	"go/token"
	"strings"

	"github.com/cedar10bits/zazat/internal/srctext"
)

func (s *source) renderNode(node ast.Node) string {
	if node == nil {
		return ""
	}
	return s.render(node, sourceRange{node.Pos(), node.End()})
}

func (s *source) render(node ast.Node, r sourceRange) string {
	if !s.validRange(r) {
		return ""
	}
	from, to := s.file.Offset(r.start), s.file.Offset(r.end)
	src := s.src[from:to]
	s.collapsed = s.collapsed[:0]
	if bytes.ContainsRune(src, '\n') {
		ast.Inspect(node, func(node ast.Node) bool {
			if node == nil || node.Pos() >= r.end {
				return false
			}
			var text string
			switch node.(type) {
			case *ast.StructType:
				text = "struct{…}"
			case *ast.InterfaceType:
				text = "interface{…}"
			default:
				return true
			}
			if node.Pos() < r.start || node.End() > r.end || node.End() <= node.Pos() {
				return true
			}
			start, end := s.file.Offset(node.Pos())-from, s.file.Offset(node.End())-from
			if !bytes.ContainsRune(src[start:end], '\n') {
				return true
			}
			s.collapsed = append(s.collapsed, srctext.Token{Text: text, Start: start, End: end})
			return false
		})
	}
	collapsed := s.collapsed
	file := s.files.AddFile("", -1, len(src))
	var scan scanner.Scanner
	scan.Init(file, src, nil, 0)
	s.tokens = s.tokens[:0]
	defer func() { clear(s.tokens) }()
	for {
		pos, tok, lit := scan.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.ILLEGAL || tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		start := file.Offset(pos)
		if len(collapsed) > 0 && start >= collapsed[0].End {
			collapsed = collapsed[1:]
		}
		if len(collapsed) > 0 && start >= collapsed[0].Start {
			if start == collapsed[0].Start {
				s.tokens = append(s.tokens, collapsed[0])
			}
			continue
		}
		end := start + len(lit)
		if lit == "" {
			end = start + len(tok.String())
		}
		if tok == token.STRING && src[start] == '`' {
			// Read the raw string end from the source because the scanner strips carriage returns.
			if close := bytes.IndexByte(src[start+1:], '`'); close >= 0 {
				end = start + close + 2
			} else {
				end = len(src)
			}
		}
		if end > len(src) {
			break
		}
		text := string(src[start:end])
		if tok == token.STRING && strings.ContainsAny(text, "\r\n") {
			text = "…"
		}
		s.tokens = append(s.tokens, srctext.Token{Text: text, Start: start, End: end})
	}
	return srctext.Join(src, s.tokens, "()[]")
}
