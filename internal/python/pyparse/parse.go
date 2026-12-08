package pyparse

import "bytes"

type StmtKind uint8

const (
	Simple StmtKind = iota
	Def
	Class
	TypeAlias
	Compound
	Stray
)

type Block struct {
	Stmts []Stmt
	End   int
}

type Stmt struct {
	Kind       StmtKind
	Tokens     []Token
	Start, End int
	Decorators [][]Token
	Name       Token
	Colon      int
	Body       *Block
	Assignment Assignment
}

type parser struct {
	*File
	at int
}

func Parse(src []byte) *File {
	p := parser{File: lex(src)}
	p.Root = p.block(false, 0)
	return p.File
}

func (p *parser) block(match bool, depth int) Block {
	var b Block
	var decorators [][]Token
	for {
		t := p.Tokens[p.at]
		switch t.Kind {
		case Dedent, EOF:
			if len(decorators) > 0 {
				p.Malformed = true
			}
			b.End = t.Start
			if t.Kind == Dedent {
				p.at++
			}
			return b
		case Indent:
			p.Malformed = true
			p.at++
			body := p.suite(false, depth)
			b.Stmts = append(b.Stmts, Stmt{Kind: Stray, Start: t.Start, End: body.End, Body: &body})
		default:
			start := p.at
			for p.Tokens[p.at].Kind != Newline {
				p.at++
			}
			ts := p.Tokens[start:p.at]
			lineEnd := p.Tokens[p.at]
			p.at++
			if lineEnd.Aborted {
				decorators = nil
				continue
			}
			if p.Text(ts[0]) == "@" {
				decorators = append(decorators, ts)
				continue
			}
			stmt := p.head(ts, match, lineEnd.Recovered)
			if len(decorators) > 0 {
				if stmt.Kind == Def || stmt.Kind == Class {
					stmt.Start = decorators[0][0].Start
					stmt.Decorators = decorators
				} else {
					p.Malformed = true
				}
				decorators = nil
			}
			switch stmt.Kind {
			case Simple:
				b.Stmts = append(b.Stmts, p.simple(ts, false)...)
				continue
			case Def, Class, Compound:
				headEnd := min(stmt.Colon+1, len(ts))
				rest := ts[headEnd:]
				switch {
				case len(rest) > 0:
					body := Block{Stmts: p.simple(rest, true), End: stmt.End}
					stmt.Body = &body
				case p.Tokens[p.at].Kind == Indent:
					p.at++
					body := p.suite(p.Text(ts[0]) == "match", depth)
					stmt.Body = &body
					headByte := ts[headEnd-1].End
					stmt.End = headByte + len(bytes.TrimRight(p.Source[headByte:body.End], " \t\r\n\f"))
				default:
					p.Malformed = true
				}
			}
			b.Stmts = append(b.Stmts, stmt)
		}
	}
}

func (p *parser) suite(match bool, depth int) Block {
	if depth < 512 {
		return p.block(match, depth+1)
	}
	p.Malformed = true
	for balance := 1; ; p.at++ {
		t := p.Tokens[p.at]
		switch t.Kind {
		case Indent:
			balance++
		case Dedent:
			balance--
		case EOF:
			return Block{End: t.Start}
		}
		if balance == 0 {
			p.at++
			return Block{End: t.Start}
		}
	}
}

func (p *parser) head(ts []Token, match, recovered bool) Stmt {
	s := Stmt{Tokens: ts, Start: ts[0].Start, End: ts[len(ts)-1].End, Colon: -1}
	first := p.Text(ts[0])
	i := 0
	if first == "async" && len(ts) > 1 {
		next := p.Text(ts[1])
		if next == "def" || next == "for" || next == "with" {
			i = 1
			first = next
		}
	}
	if first == "def" || first == "class" {
		if i+1 < len(ts) && p.identifier(ts[i+1]) {
			s.Name = ts[i+1]
			j := i + 2
			if p.is(ts, j, "[") {
				j = p.groupEnd(ts, j)
			}
			params := p.is(ts, j, "(")
			if params {
				j = p.groupEnd(ts, j)
			}
			if (first == "class" || params) && j > 0 {
				switch {
				case p.is(ts, j, ":"):
					s.Colon = j
				case first == "def" && p.is(ts, j, "->"):
					if colon := p.find(ts[j+1:], ":"); colon > 0 {
						s.Colon = j + 1 + colon
					}
				}
			}
			if s.Colon < 0 && recovered && (j < 0 || params) {
				s.Colon = len(ts)
			}
			if s.Colon >= 0 {
				s.Kind = Def
				if first == "class" {
					s.Kind = Class
				}
				return s
			}
		}
		p.Malformed = true
		return s
	}
	colon := p.find(ts, ":")
	if hardCompound(first) || first == "case" && match || colon == len(ts)-1 {
		if colon < 0 {
			p.Malformed = true
			return s
		}
		s.Kind, s.Colon = Compound, colon
	}
	return s
}

func hardCompound(s string) bool {
	switch s {
	case "if", "elif", "else", "while", "for", "try", "except", "finally", "with":
		return true
	}
	return false
}

func (p *parser) simple(ts []Token, inline bool) []Stmt {
	var out []Stmt
	for _, part := range p.split(ts, ";") {
		if len(part) == 0 {
			continue
		}
		s := Stmt{Tokens: part, Start: part[0].Start, End: part[len(part)-1].End}
		first := p.Text(part[0])
		if inline && (hardCompound(first) || first == "def" || first == "class" || first == "async" && len(part) > 1 && (p.is(part, 1, "def") || p.is(part, 1, "with") || p.is(part, 1, "for"))) {
			p.Malformed = true
		}
		if first == "type" && len(part) > 2 && p.identifier(part[1]) && (p.is(part, 2, "[") || p.is(part, 2, "=")) {
			equal := 2
			if p.is(part, equal, "[") {
				equal = p.groupEnd(part, equal)
			}
			if !p.is(part, equal, "=") || equal+1 == len(part) {
				p.Malformed = true
			} else {
				s.Kind, s.Name = TypeAlias, part[1]
			}
		} else {
			s.Assignment = p.assignment(part)
		}
		out = append(out, s)
	}
	return out
}
