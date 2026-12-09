// Package srctext provides shared helpers for rendering source text.
package srctext

import (
	"bytes"
	"strings"
)

type Token struct {
	Text       string
	Start, End int
}

// Join implements the line-break rules of J23. brackets lists open/close
// pairs, such as "()[]". Join may overwrite toks.
func Join(src []byte, toks []Token, brackets string) string {
	brackets = brackets[:len(brackets)/2*2]
	kept := toks[:0]
	for _, t := range toks {
		if hasBracket(brackets, t.Text, 1) && len(kept) > 0 {
			if last := kept[len(kept)-1]; last.Text == "," && bytes.IndexByte(src[last.End:t.Start], '\n') >= 0 {
				kept = kept[:len(kept)-1]
			}
		}
		kept = append(kept, t)
	}
	var size int
	for i, t := range kept {
		size += len(t.Text)
		if i > 0 && joinSpace(src, kept[i-1], t, brackets) {
			size++
		}
	}
	var b strings.Builder
	b.Grow(size)
	for i, t := range kept {
		if i > 0 && joinSpace(src, kept[i-1], t, brackets) {
			b.WriteByte(' ')
		}
		b.WriteString(t.Text)
	}
	return b.String()
}

func joinSpace(src []byte, prev, next Token, brackets string) bool {
	gap := src[prev.End:next.Start]
	return len(gap) > 0 && (!(hasBracket(brackets, prev.Text, 0) || hasBracket(brackets, next.Text, 1)) || bytes.IndexByte(gap, '\n') < 0)
}

func hasBracket(brackets, text string, offset int) bool {
	if len(text) != 1 {
		return false
	}
	for i := offset; i < len(brackets); i += 2 {
		if brackets[i] == text[0] {
			return true
		}
	}
	return false
}

// Blank reports whether gap holds only whitespace with at most maxBreaks
// line breaks (no limit when negative).
func Blank(gap []byte, maxBreaks int) bool {
	breaks := 0
	for _, b := range gap {
		switch b {
		case '\n':
			breaks++
		case ' ', '\t', '\r', '\f':
		default:
			return false
		}
	}
	return maxBreaks < 0 || breaks <= maxBreaks
}

func StartsOwnLine(src []byte, at int) bool {
	for i := at - 1; i >= 0; i-- {
		switch src[i] {
		case '\n':
			return true
		case ' ', '\t':
		default:
			return false
		}
	}
	return true
}
