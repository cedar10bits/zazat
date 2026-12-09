package python

import (
	"bytes"
	"strings"
	"unicode"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/python/pyparse"
)

func (f *source) collectDocstrings(b *pyparse.Block) {
	if b == nil {
		return
	}
	for _, s := range b.Stmts {
		if (s.Kind == pyparse.Def || s.Kind == pyparse.Class) && s.Body != nil && len(s.Body.Stmts) > 0 {
			if r, ok := f.docstring(s.Body.Stmts[0]); ok {
				f.docstrings = append(f.docstrings, r)
			}
		}
		f.collectDocstrings(s.Body)
	}
}

func stringParts(text string) (prefix, content string, ok bool) {
	q := strings.IndexAny(text, "\"'")
	if q < 0 {
		return "", "", false
	}
	width := 1
	if len(text) >= q+3 && text[q] == text[q+1] && text[q] == text[q+2] {
		width = 3
	}
	if len(text) < q+2*width || !strings.HasSuffix(text, text[q:q+width]) {
		return "", "", false
	}
	return text[:q], text[q+width : len(text)-width], true
}

func (f *source) docstring(s pyparse.Stmt) (definition.LineRange, bool) {
	empty := definition.LineRange{}
	if s.Kind != pyparse.Simple {
		return empty, false
	}
	summary := 0
	for _, t := range s.Tokens {
		if t.Kind != pyparse.String {
			return empty, false
		}
		prefix, content, ok := stringParts(f.Text(t))
		if !ok || strings.Trim(prefix, "rRuU") != "" {
			return empty, false
		}
		if summary == 0 {
			if !strings.ContainsAny(prefix, "rR") {
				content = strings.ReplaceAll(content, "\\\n", " \n")
				content = strings.ReplaceAll(content, "\\\r\n", " \r\n")
			}
			if i := strings.IndexFunc(content, func(r rune) bool { return !unicode.IsSpace(r) }); i >= 0 {
				summary = f.Line(t.Start()) + strings.Count(content[:i], "\n")
			}
		}
	}
	if summary == 0 {
		return empty, false
	}
	end := f.Line(s.End - 1)
	rest := f.Source[s.End:]
	if i := bytes.IndexByte(rest, '\n'); i >= 0 {
		rest = rest[:i]
	}
	if len(bytes.TrimSpace(rest)) != 0 {
		end--
	}
	r := definition.LineRange{Start: summary + 1, End: end}
	return r, end-summary >= 2
}
