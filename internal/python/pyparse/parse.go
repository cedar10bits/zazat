package pyparse

import (
	"bytes"
	"errors"
	"math"
)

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

type Parser struct {
	tokens, comments []Token
	lines            []int
	stmts            runs[Stmt]
	shapes           runs[Shape]
	blocks           []Block
	parts            [][]Token
}

// Release invalidates the last File and clears references held by scratch.
func (p *Parser) Release() {
	p.stmts.reset()
	p.shapes.reset()
	clear(p.blocks)
	clear(p.parts)
	p.blocks, p.parts = p.blocks[:0], p.parts[:0]
}

type runs[T any] struct {
	stack, arena []T
}

func (r *runs[T]) take(start int) []T {
	if start == len(r.stack) {
		return nil
	}
	from := len(r.arena)
	r.arena = append(r.arena, r.stack[start:]...)
	clear(r.stack[start:])
	r.stack = r.stack[:start]
	return r.arena[from:len(r.arena):len(r.arena)]
}

func (r *runs[T]) reset() {
	clear(r.stack)
	clear(r.arena)
	r.stack, r.arena = r.stack[:0], r.arena[:0]
}

type parser struct {
	*File
	*Parser
	at int
}

// ErrTooLarge reports a source that exceeds the supported offset range.
var ErrTooLarge = errors.New("source too large (max 4 GiB)")

func Parse(src []byte) (*File, error) {
	return new(Parser).Parse(src)
}

// Parse returns a File valid until the next Parse or Release on p. The source
// must remain unchanged while the File is in use.
func (p *Parser) Parse(src []byte) (*File, error) {
	return p.parseLimited(src, math.MaxUint32)
}

func (p *Parser) parseLimited(src []byte, limit uint64) (*File, error) {
	p.Release()
	if uint64(len(src)) > limit {
		return nil, ErrTooLarge
	}
	state := parser{File: p.lex(src), Parser: p}
	state.Root = state.block(false, 0)
	return state.File, nil
}

func (p *parser) saveBlock(b Block) *Block {
	p.blocks = append(p.blocks, b)
	return &p.blocks[len(p.blocks)-1]
}

func (p *parser) block(match bool, depth int) Block {
	start := len(p.stmts.stack)
	var decorators [][]Token
	for {
		t := p.Tokens[p.at]
		switch t.Kind {
		case Dedent, EOF:
			if len(decorators) > 0 {
				p.Malformed = true
			}
			if t.Kind == Dedent {
				p.at++
			}
			b := Block{End: t.Start()}
			if depth == 0 {
				if len(p.stmts.stack) != 0 {
					b.Stmts = p.stmts.stack[:len(p.stmts.stack):len(p.stmts.stack)]
				}
			} else {
				b.Stmts = p.stmts.take(start)
			}
			return b
		case Indent:
			p.Malformed = true
			p.at++
			body := p.suite(false, depth)
			p.stmts.stack = append(p.stmts.stack, Stmt{Kind: Stray, Start: t.Start(), End: body.End, Body: p.saveBlock(body)})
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
			if p.TextIs(ts[0], "@") {
				decorators = append(decorators, ts)
				continue
			}
			stmt := p.head(ts, match, lineEnd.Recovered)
			if len(decorators) > 0 {
				if stmt.Kind == Def || stmt.Kind == Class {
					stmt.Start = decorators[0][0].Start()
					stmt.Decorators = decorators
				} else {
					p.Malformed = true
				}
				decorators = nil
			}
			switch stmt.Kind {
			case Simple:
				p.simple(ts, false)
				continue
			case Def, Class, Compound:
				headEnd := min(stmt.Colon+1, len(ts))
				rest := ts[headEnd:]
				switch {
				case len(rest) > 0:
					bodyStart := len(p.stmts.stack)
					p.simple(rest, true)
					body := Block{Stmts: p.stmts.take(bodyStart), End: stmt.End}
					stmt.Body = p.saveBlock(body)
				case p.Tokens[p.at].Kind == Indent:
					p.at++
					body := p.suite(p.TextIs(ts[0], "match"), depth)
					stmt.Body = p.saveBlock(body)
					headByte := ts[headEnd-1].End()
					stmt.End = headByte + len(bytes.TrimRight(p.Source[headByte:body.End], " \t\r\n\f"))
				default:
					p.Malformed = true
				}
			}
			p.stmts.stack = append(p.stmts.stack, stmt)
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
			return Block{End: t.Start()}
		}
		if balance == 0 {
			p.at++
			return Block{End: t.Start()}
		}
	}
}

func (p *parser) head(ts []Token, match, recovered bool) Stmt {
	s := Stmt{Tokens: ts, Start: ts[0].Start(), End: ts[len(ts)-1].End(), Colon: -1}
	first := p.tokenBytes(ts[0])
	i := 0
	if string(first) == "async" && len(ts) > 1 {
		next := p.tokenBytes(ts[1])
		if string(next) == "def" || string(next) == "for" || string(next) == "with" {
			i = 1
			first = next
		}
	}
	if string(first) == "def" || string(first) == "class" {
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
			if (string(first) == "class" || params) && j > 0 {
				switch {
				case p.is(ts, j, ":"):
					s.Colon = j
				case string(first) == "def" && p.is(ts, j, "->"):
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
				if string(first) == "class" {
					s.Kind = Class
				}
				return s
			}
		}
		p.Malformed = true
		return s
	}
	colon := p.find(ts, ":")
	if hardCompound(first) || string(first) == "case" && match || colon == len(ts)-1 {
		if colon < 0 {
			p.Malformed = true
			return s
		}
		s.Kind, s.Colon = Compound, colon
	}
	return s
}

func hardCompound(s []byte) bool {
	switch string(s) {
	case "if", "elif", "else", "while", "for", "try", "except", "finally", "with":
		return true
	}
	return false
}

func (p *parser) simple(ts []Token, inline bool) {
	defer p.releaseParts(len(p.parts))
	for _, part := range p.split(ts, ";") {
		if len(part) == 0 {
			continue
		}
		s := Stmt{Tokens: part, Start: part[0].Start(), End: part[len(part)-1].End()}
		first := p.tokenBytes(part[0])
		if inline && (hardCompound(first) || string(first) == "def" || string(first) == "class" || string(first) == "async" && len(part) > 1 && (p.is(part, 1, "def") || p.is(part, 1, "with") || p.is(part, 1, "for"))) {
			p.Malformed = true
		}
		if string(first) == "type" && len(part) > 2 && p.identifier(part[1]) && (p.is(part, 2, "[") || p.is(part, 2, "=")) {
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
		p.stmts.stack = append(p.stmts.stack, s)
	}
}
