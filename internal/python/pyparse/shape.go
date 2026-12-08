package pyparse

type ShapeKind uint8

const (
	Other ShapeKind = iota
	Identifier
	Attribute
	Subscript
	Call
	Tuple
	List
	Paren
	Starred
	StringValue
	NumberValue
)

type Shape struct {
	Kind     ShapeKind
	Tokens   []Token
	Elements []Shape
}

type Assignment struct {
	Targets    []Shape
	Annotation []Token
	Value      Shape
	Add        bool
}

func (f *File) is(ts []Token, i int, s string) bool {
	return i >= 0 && i < len(ts) && f.Text(ts[i]) == s
}

func (f *File) groupEnd(ts []Token, start int) int {
	depth := 0
	for i := start; i < len(ts); i++ {
		depth += f.delta(ts[i])
		if depth == 0 {
			return i + 1
		}
	}
	return -1
}

func (f *File) delta(t Token) int {
	if t.Kind == Op && t.End-t.Start == 1 {
		switch f.Source[t.Start] {
		case '(', '[', '{':
			return 1
		case ')', ']', '}':
			return -1
		}
	}
	return 0
}

func (f *File) separators(ts []Token, sep string, visit func(int) bool) {
	depth, lambdas := 0, 0
	for i, t := range ts {
		if depth == 0 {
			switch s := f.Text(t); {
			case s == "lambda":
				if sep == "=" {
					return
				}
				lambdas++
			case s == ":" && lambdas > 0:
				lambdas--
			case s == sep && (lambdas == 0 || sep == ";"):
				if !visit(i) {
					return
				}
			}
		}
		depth += f.delta(t)
	}
}

func (f *File) find(ts []Token, sep string) int {
	at := -1
	f.separators(ts, sep, func(i int) bool { at = i; return false })
	return at
}

func (f *File) split(ts []Token, sep string) [][]Token {
	var out [][]Token
	start := 0
	f.separators(ts, sep, func(i int) bool {
		out = append(out, ts[start:i])
		start = i + 1
		return true
	})
	return append(out, ts[start:])
}

func keyword(s string) bool {
	switch s {
	case "False", "None", "True", "and", "as", "assert", "async", "await", "break", "class", "continue", "def", "del", "elif", "else", "except", "finally", "for", "from", "global", "if", "import", "in", "is", "lambda", "nonlocal", "not", "or", "pass", "raise", "return", "try", "while", "with", "yield":
		return true
	}
	return false
}

func (f *File) identifier(t Token) bool { return t.Kind == Name && !keyword(f.Text(t)) }

func (f *File) shape(ts []Token, depth int) Shape {
	s := Shape{Tokens: ts}
	if len(ts) == 0 || depth > 256 {
		return s
	}
	if parts := f.split(ts, ","); len(parts) > 1 {
		s.Kind = Tuple
		s.Elements = f.elements(parts, depth)
		return s
	}
	if f.is(ts, 0, "*") {
		s.Kind = Starred
		s.Elements = []Shape{f.shape(ts[1:], depth+1)}
		return s
	}
	if len(ts) == 1 {
		switch {
		case f.identifier(ts[0]):
			s.Kind = Identifier
		case ts[0].Kind == String:
			s.Kind = StringValue
		case ts[0].Kind == Number:
			s.Kind = NumberValue
		}
		return s
	}
	if (f.is(ts, 0, "(") || f.is(ts, 0, "[")) && f.groupEnd(ts, 0) == len(ts) {
		parts := f.split(ts[1:len(ts)-1], ",")
		switch {
		case f.is(ts, 0, "["):
			s.Kind = List
		case len(parts) > 1 || len(ts) == 2:
			s.Kind = Tuple
		default:
			s.Kind = Paren
		}
		s.Elements = f.elements(parts, depth)
		return s
	}
	// A target trailer must extend a primary, not a binary or unary expression.
	i := 1
	switch {
	case ts[0].Kind == String:
		for i < len(ts) && ts[i].Kind == String {
			i++
		}
	case f.identifier(ts[0]), ts[0].Kind == Number, f.is(ts, 0, "True"), f.is(ts, 0, "False"), f.is(ts, 0, "None"), f.is(ts, 0, "..."):
	case f.delta(ts[0]) == 1:
		i = f.groupEnd(ts, 0)
	default:
		return s
	}
	for i > 0 && i < len(ts) {
		switch {
		case f.is(ts, i, ".") && i+1 < len(ts) && f.identifier(ts[i+1]):
			s.Kind = Attribute
			i += 2
		case f.is(ts, i, "["):
			s.Kind = Subscript
			i = f.groupEnd(ts, i)
		case f.is(ts, i, "("):
			s.Kind = Call
			i = f.groupEnd(ts, i)
		default:
			i = -1
		}
	}
	if i != len(ts) {
		s.Kind = Other
	}
	return s
}

func (f *File) elements(parts [][]Token, depth int) []Shape {
	if len(parts[len(parts)-1]) == 0 {
		parts = parts[:len(parts)-1]
	}
	var shapes []Shape
	for _, part := range parts {
		shapes = append(shapes, f.shape(part, depth+1))
	}
	return shapes
}

func validTarget(s Shape, annotated bool) bool {
	switch s.Kind {
	case Identifier, Attribute, Subscript:
		return true
	case Paren:
		return validTarget(s.Elements[0], annotated)
	case Tuple, List:
		if annotated {
			return false
		}
		starred := false
		for _, e := range s.Elements {
			if e.Kind == Starred {
				if starred {
					return false
				}
				starred = true
				e = e.Elements[0]
			}
			if !validTarget(e, false) {
				return false
			}
		}
		return true
	}
	return false
}

func (f *File) assignment(ts []Token) Assignment {
	first := f.Text(ts[0])
	switch first {
	case "True", "False", "None":
	default:
		if keyword(first) {
			return Assignment{}
		}
	}
	parts := f.split(ts, "=")
	left := parts[0]
	if len(parts) == 1 && f.is(ts, 0, "__all__") && f.is(ts, 1, "+=") {
		return Assignment{Value: f.shape(ts[2:], 0), Add: true}
	}
	var a Assignment
	if colon := f.find(left, ":"); colon >= 0 {
		a.Annotation = left[colon+1:]
		left = left[:colon]
	}
	if len(parts) == 1 && a.Annotation == nil {
		return a
	}
	targets := parts
	if len(parts) > 1 {
		a.Value = f.shape(parts[len(parts)-1], 0)
		targets = parts[:len(parts)-1]
	}
	for i, part := range targets {
		if i == 0 {
			part = left
		}
		a.Targets = append(a.Targets, f.shape(part, 0))
	}
	for _, target := range a.Targets {
		if !validTarget(target, a.Annotation != nil) {
			f.Malformed = true
			return Assignment{}
		}
	}
	if len(parts) > 1 && len(a.Value.Tokens) == 0 || a.Annotation != nil && len(a.Annotation) == 0 {
		f.Malformed = true
		return Assignment{}
	}
	return a
}
