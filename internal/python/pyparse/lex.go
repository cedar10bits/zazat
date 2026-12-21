package pyparse

import (
	"bytes"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Kind uint8

const (
	Name Kind = iota
	Number
	String
	Op
	Error
	Newline
	Indent
	Dedent
	EOF
)

type Token struct {
	start, end                 uint32
	Kind                       Kind
	Interp, Aborted, Recovered bool
}

func (t Token) Start() int          { return int(t.start) }
func (t Token) End() int            { return int(t.end) }
func tokenOffset(offset int) uint32 { return uint32(offset) }
func newToken(k Kind, start, end int) Token {
	return Token{start: tokenOffset(start), end: tokenOffset(end), Kind: k}
}
func (t *Token) setEnd(end int) { t.end = tokenOffset(end) }

type File struct {
	Source           []byte
	Tokens, Comments []Token
	Malformed        bool
	Root             Block
	lines            []int
}

func (f *File) tokenBytes(t Token) []byte        { return f.Source[t.Start():t.End()] }
func (f *File) Text(t Token) string              { return string(f.tokenBytes(t)) }
func (f *File) TextIs(t Token, text string) bool { return string(f.tokenBytes(t)) == text }
func (f *File) Line(at int) int {
	return sort.Search(len(f.lines), func(i int) bool { return f.lines[i] > at })
}
func (f *File) Column(at int) int { return at - f.lines[f.Line(at)-1] }

type lexer struct {
	*File
	src             []byte
	at              int
	statementIndent int
	resuming        bool
	strayQuote      int
}

func newline(c byte) bool { return c == '\n' || c == '\r' }
func asciiNameStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func identifierRune(r rune, continuation bool) bool {
	if r < utf8.RuneSelf {
		return asciiNameStart(byte(r)) || continuation && digit(byte(r))
	}
	if unicode.Is(unicode.Pattern_Syntax, r) || unicode.Is(unicode.Pattern_White_Space, r) {
		return false
	}
	// XID exclusions verified against CPython's Unicode 17.0.0 tables.
	switch r {
	case '\u037A', '\u309B', '\u309C', '\uFDFA', '\uFDFB',
		'\uFE70', '\uFE72', '\uFE74', '\uFE76', '\uFE78', '\uFE7A', '\uFE7C', '\uFE7E':
		return false
	case '\u0E33', '\u0EB3', '\uFF9E', '\uFF9F':
		return continuation
	}
	if r >= '\uFC5E' && r <= '\uFC63' {
		return false
	}
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Other_ID_Start, r) ||
		continuation && unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc, unicode.Other_ID_Continue)
}
func digit(c byte) bool      { return c >= '0' && c <= '9' }
func horizontal(c byte) bool { return c == ' ' || c == '\t' || c == '\f' }

func (l *lexer) peek(delta int) byte {
	if l.at+delta >= len(l.src) {
		return 0
	}
	return l.src[l.at+delta]
}
func (l *lexer) breakLine() {
	if l.peek(0) == '\r' && l.peek(1) == '\n' {
		l.at++
	}
	l.at++
}
func (l *lexer) emit(k Kind, start, end int, aborted bool) {
	t := newToken(k, start, end)
	t.Aborted = aborted
	l.Tokens = append(l.Tokens, t)
}
func (l *lexer) comment() {
	start := l.at
	for l.at < len(l.src) && !newline(l.peek(0)) {
		l.at++
	}
	l.Comments = append(l.Comments, newToken(Op, start, l.at))
}

func indentation(s []byte) (size, col int) {
	for size < len(s) {
		switch s[size] {
		case ' ':
			col++
		case '\t':
			col = (col/8 + 1) * 8
		case '\f':
			col = 0
		default:
			return size, col
		}
		size++
	}
	return size, col
}

func (p *Parser) lex(src []byte) *File {
	f := &File{
		Source:   src,
		Tokens:   slices.Grow(p.tokens[:0], len(src)/4+16),
		Comments: p.comments[:0],
		lines:    append(p.lines[:0], 0),
	}
	for i, b := range src {
		if b == '\n' {
			f.lines = append(f.lines, i+1)
		}
	}
	l := lexer{File: f, src: src, strayQuote: -1}
	levels := []int{0}
	var pending []struct{ at, col int }
	var brackets []byte
	physical, active, continued := true, false, false
	last, logicalStart := 0, 0
	closeLevels := func(col, at int) {
		for len(levels) > 1 && levels[len(levels)-1] > col {
			l.emit(Dedent, at, at, false)
			levels = levels[:len(levels)-1]
		}
	}
	for l.at < len(src) {
		if physical {
			size, col := indentation(l.src[l.at:])
			l.at += size
			physical = false
			switch {
			case l.at == len(src):
				continue
			case l.at == l.strayQuote:
				l.at += 3
				continue
			case l.peek(0) == '#':
				if !active {
					pending = append(pending, struct{ at, col int }{l.at, col})
				}
			case !newline(l.peek(0)):
				if len(brackets) > 0 && declarationStart(l.src[l.at:]) {
					f.Malformed = true
					brackets = nil
					l.emit(Newline, l.at, l.at, true)
					active = false
				}
				if !active && !continued {
					top := levels[len(levels)-1]
					for _, c := range pending {
						closeLevels(max(col, c.col), c.at)
					}
					pending = nil
					closeLevels(col, l.at)
					if col > levels[len(levels)-1] {
						if col < top {
							f.Malformed = true
						} else {
							levels = append(levels, col)
							l.emit(Indent, l.at, l.at, false)
						}
					}
				}
			}
			continued = false
			l.statementIndent = levels[len(levels)-1]
		}
		c := l.peek(0)
		switch {
		case horizontal(c):
			l.at++
		case c == '#':
			l.comment()
		case newline(c):
			if len(brackets) == 0 && active {
				l.emit(Newline, last, last, false)
				active = false
			}
			l.breakLine()
			physical = true
		case c == '\\' && newline(l.peek(1)):
			l.at++
			l.breakLine()
			physical, continued = true, true
		default:
			if !active {
				logicalStart = len(l.Tokens)
			}
			t := l.token(0)
			if t.Kind == Op && t.End() == t.Start()+1 {
				switch c {
				case '(', '[', '{':
					brackets = append(brackets, c)
				case ')', ']', '}':
					if len(brackets) == 0 {
						f.Malformed = true
						continue
					}
					if !pair(brackets[len(brackets)-1], c) {
						f.Malformed = true
					}
					brackets = brackets[:len(brackets)-1]
				}
			}
			if l.resuming && len(brackets) > 0 && logicalStart < len(l.Tokens) &&
				declarationStart(l.src[l.Tokens[logicalStart].Start():]) {
				t.setEnd(l.recoverSuiteStart(t))
			}
			l.Tokens = append(l.Tokens, t)
			last = t.End()
			active = true
			if l.resuming {
				recovered := newToken(Newline, last, last)
				recovered.Recovered = true
				l.Tokens = append(l.Tokens, recovered)
				brackets = nil
				l.resuming, active = false, false
			}
		}
	}
	if continued {
		f.Malformed = true
	}
	if active {
		if len(brackets) > 0 {
			f.Malformed = true
		}
		l.emit(Newline, last, last, len(brackets) > 0)
	}
	for _, c := range pending {
		closeLevels(c.col, c.at)
	}
	closeLevels(0, len(src))
	l.emit(EOF, len(src), len(src), false)
	p.tokens, p.comments, p.lines = f.Tokens, f.Comments, f.lines
	return f
}

func declarationStart(s []byte) bool {
	if afterKeyword(s, "async") {
		s = bytes.TrimLeft(s[len("async"):], " \t\f")
		return afterKeyword(s, "def")
	}
	return afterKeyword(s, "def") || afterKeyword(s, "class")
}

func afterKeyword(s []byte, keyword string) bool {
	return len(s) >= len(keyword) && string(s[:len(keyword)]) == keyword && (len(s) == len(keyword) || horizontal(s[len(keyword)]) || newline(s[len(keyword)]))
}

func pair(open, close byte) bool {
	return open == '(' && close == ')' || open == '[' && close == ']' || open == '{' && close == '}'
}
func quote(c byte) bool { return c == '\'' || c == '"' }

func lowerPrefix(lower *[2]byte, src []byte) []byte {
	for i, c := range src {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		lower[i] = c
	}
	return lower[:len(src)]
}

func stringPrefix(prefix []byte) bool {
	switch string(prefix) {
	case "r", "b", "u", "f", "t", "br", "rb", "fr", "rf", "tr", "rt":
		return true
	}
	return false
}

func (l *lexer) token(depth int) Token {
	start := l.at
	c := l.peek(0)
	kind, interp := Op, false
	switch {
	case quote(c):
		kind, interp = l.stringToken(nil, depth)
	case asciiNameStart(c) || c >= utf8.RuneSelf:
		kind = l.name()
		if quote(l.peek(0)) && l.at-start <= 2 {
			var lower [2]byte
			prefix := lowerPrefix(&lower, l.src[start:l.at])
			if stringPrefix(prefix) {
				kind, interp = l.stringToken(prefix, depth)
			}
		}
	case digit(c) || c == '.' && digit(l.peek(1)):
		kind = Number
		based := c == '0' && strings.ContainsRune("xXoObB", rune(l.peek(1)))
		for asciiNameStart(l.peek(0)) || digit(l.peek(0)) || l.peek(0) == '.' {
			b := l.peek(0)
			l.at++
			if !based && (b == 'e' || b == 'E') && (l.peek(0) == '+' || l.peek(0) == '-') {
				l.at++
			}
		}
	default:
		l.at++
		if strings.ContainsRune("+-*/%@&|^~:=<>.,;()[]{}", rune(c)) || c == '!' && l.peek(0) == '=' || c == '?' && l.peek(0) == '?' {
			for _, op := range [...]string{"**=", "//=", "<<=", ">>=", "...", "**", "//", "<<", ">>", "->", ":=", "==", "!=", "<=", ">=", "+=", "-=", "*=", "/=", "%=", "@=", "&=", "|=", "^=", "??"} {
				if op[0] == c && len(l.src)-start >= len(op) && string(l.src[start:start+len(op)]) == op {
					l.at = start + len(op)
					break
				}
			}
		} else {
			kind = Error
			l.Malformed = true
		}
	}
	t := newToken(kind, start, l.at)
	t.Interp = interp
	return t
}

func (l *lexer) name() Kind {
	r, size := utf8.DecodeRune(l.src[l.at:])
	l.at += size
	if !identifierRune(r, false) {
		l.Malformed = true
		return Error
	}
	for l.at < len(l.src) {
		c := l.peek(0)
		if c < utf8.RuneSelf {
			if !asciiNameStart(c) && !digit(c) {
				break
			}
			l.at++
			continue
		}
		r, size = utf8.DecodeRune(l.src[l.at:])
		if !identifierRune(r, true) {
			break
		}
		l.at += size
	}
	return Name
}

func (l *lexer) escape() {
	l.at++
	if newline(l.peek(0)) {
		l.breakLine()
	} else if l.at < len(l.src) {
		l.at++
	}
}

func (l *lexer) namedEscape(delim []byte) bool {
	if !bytes.HasPrefix(l.src[l.at:], []byte(`\N{`)) {
		return false
	}
	name := l.src[l.at+3:]
	end := bytes.IndexAny(name, "}\r\n"+string(delim[:1]))
	if end < 0 || name[end] != '}' {
		return false
	}
	l.at += 4 + end
	return true
}

func (l *lexer) stringToken(prefix []byte, depth int) (Kind, bool) {
	width := 1
	q := l.peek(0)
	if l.peek(1) == q && l.peek(2) == q {
		width = 3
	}
	delim := l.src[l.at : l.at+width]
	l.at += width
	content := l.at
	interpolated := bytes.ContainsAny(prefix, "ft")
	raw := bytes.IndexByte(prefix, 'r') >= 0
	interp := false
	for l.at < len(l.src) {
		c := l.peek(0)
		switch {
		case bytes.HasPrefix(l.src[l.at:], delim):
			// A bare name cannot follow a string atom. This quote may start a later literal.
			if width == 3 && depth == 0 && startsBareName(l.src[l.at+width:]) && l.recoverTriple(content, l.at) {
				return Error, interp
			}
			l.at += width
			return String, interp
		case width == 1 && newline(c):
			l.Malformed = true
			return Error, interp
		case c == '\\' && interpolated && !raw && l.namedEscape(delim):
		case c == '\\' && !(interpolated && (l.peek(1) == '{' || l.peek(1) == '}')):
			l.escape()
		case interpolated && (c == '{' || c == '}') && l.peek(1) == c:
			l.at += 2
		case interpolated && c == '{':
			interp = true
			l.at++
			start := l.at
			if !l.field(delim, raw, depth+1) {
				l.Malformed = true
				if width == 1 {
					// Valid fields can span lines. Recover at the first break only after a field fails.
					l.at = len(l.src)
					if end := bytes.IndexAny(l.src[start:], "\r\n"); end >= 0 {
						l.at = start + end
					}
				} else {
					closeAt := l.at
					closed := bytes.HasPrefix(l.src[closeAt:], delim)
					limit := len(l.src)
					if closed {
						limit = closeAt
					}
					if depth == 0 && l.recoverTriple(content, limit) {
						if closed && standaloneQuote(l.src, closeAt) {
							l.strayQuote = closeAt
						}
					} else if closed {
						l.at += width
					} else if depth == 0 && l.at == len(l.src) {
						l.resuming = true
					}
				}
				return Error, interp
			}
		case interpolated && c == '}':
			l.Malformed = true
			l.at++
		default:
			l.at++
		}
	}
	l.Malformed = true
	if width == 3 && depth == 0 {
		l.recoverTriple(content, l.at)
		l.resuming = true
	}
	return Error, interp
}

func startsBareName(s []byte) bool {
	s = bytes.TrimLeft(s, " \t\f")
	r, _ := utf8.DecodeRune(s)
	if !identifierRune(r, false) {
		return false
	}
	var lower [2]byte
	for i := 0; i < len(s); {
		r, width := utf8.DecodeRune(s[i:])
		if !identifierRune(r, true) {
			if i <= 2 && quote(s[i]) && stringPrefix(lowerPrefix(&lower, s[:i])) {
				return false
			}
			return !keyword(s[:i])
		}
		i += width
	}
	return !keyword(s)
}

func standaloneQuote(src []byte, at int) bool {
	start := bytes.LastIndexAny(src[:at], "\r\n") + 1
	size, _ := indentation(src[start:at])
	tail := bytes.TrimLeft(src[at+3:], " \t\f")
	return start+size == at && (len(tail) == 0 || newline(tail[0]))
}

func (l *lexer) recoverTriple(content, limit int) bool {
	region := l.src[content:limit]
	for {
		end := bytes.IndexAny(region, "\r\n")
		if end < 0 {
			return false
		}
		boundary := limit - len(region) + end
		region = region[end+1:]
		if l.src[boundary] == '\r' && bytes.HasPrefix(region, []byte("\n")) {
			region = region[1:]
		}
		size, col := indentation(region)
		if col > l.statementIndent {
			continue
		}
		line := region[size:]
		if end := bytes.IndexAny(line, "\r\n"); end >= 0 {
			line = line[:end]
		}
		if declarationStart(line) || bytes.HasPrefix(line, []byte("@")) || assignmentStart(line) {
			l.at = boundary
			l.Malformed, l.resuming = true, true
			return true
		}
	}
}

func (l *lexer) recoverSuiteStart(t Token) int {
	region := l.src[t.Start():t.End()]
	end := bytes.IndexAny(region, "\r\n")
	if end < 0 {
		return t.End()
	}
	boundary := t.Start() + end
	next := bytes.TrimLeft(region[end:], "\r\n")
	for len(next) != 0 {
		size, col := indentation(next)
		text := next[size:]
		if len(text) == 0 {
			break
		}
		if text[0] != '#' && !newline(text[0]) {
			if col > l.statementIndent {
				l.at = boundary
				return boundary
			}
			break
		}
		end := bytes.IndexAny(text, "\r\n")
		if end < 0 {
			break
		}
		next = bytes.TrimLeft(text[end:], "\r\n")
	}
	return t.End()
}

func assignmentStart(line []byte) bool {
	left, right, ok := bytes.Cut(line, []byte("="))
	if !ok || bytes.HasPrefix(right, []byte("=")) {
		return false
	}
	name, _, _ := bytes.Cut(left, []byte(":"))
	name = bytes.TrimSpace(name)
	for i := 0; i < len(name); {
		r, width := utf8.DecodeRune(name[i:])
		if !identifierRune(r, i != 0) {
			return false
		}
		i += width
	}
	return len(name) != 0 && !keyword(name)
}

func (l *lexer) field(delim []byte, raw bool, depth int) bool {
	if depth > 256 {
		return false
	}
	var brackets []byte
	for l.at < len(l.src) {
		c := l.peek(0)
		switch {
		case c == '}' && len(brackets) == 0:
			l.at++
			return true
		case c == ':' && len(brackets) == 0:
			l.at++
			return l.formatSpec(delim, raw, depth)
		case c == '#':
			for l.at < len(l.src) && !newline(l.peek(0)) {
				l.at++
			}
		case horizontal(c) || newline(c):
			l.at++
		case c == '!' && l.peek(1) != '=':
			l.at++
		case c == '\\' && newline(l.peek(1)):
			l.escape()
		default:
			t := l.token(depth)
			if t.Kind == Error {
				return false
			}
			if t.Kind == Op && t.End() == t.Start()+1 {
				switch c {
				case '(', '[', '{':
					brackets = append(brackets, c)
				case ')', ']', '}':
					if len(brackets) == 0 || !pair(brackets[len(brackets)-1], c) {
						l.Malformed = true
					}
					if len(brackets) > 0 {
						brackets = brackets[:len(brackets)-1]
					}
				}
			}
		}
	}
	return false
}

func (l *lexer) formatSpec(delim []byte, raw bool, depth int) bool {
	for l.at < len(l.src) {
		c := l.peek(0)
		switch {
		case bytes.HasPrefix(l.src[l.at:], delim), len(delim) == 1 && newline(c):
			return false
		case c == '}':
			l.at++
			return true
		case c == '{':
			l.at++
			if !l.field(delim, raw, depth+1) {
				return false
			}
		case c == '\\' && !raw && l.namedEscape(delim):
		case c == '\\' && l.peek(1) != '{' && l.peek(1) != '}':
			l.escape()
		default:
			l.at++
		}
	}
	return false
}

func (f *File) Multiline(t Token) bool {
	return bytes.ContainsAny(f.Source[t.Start():t.End()], "\r\n")
}
