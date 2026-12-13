package cli

import (
	"bytes"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode"
	"unicode/utf8"
)

type literal struct {
	text string
	fold bool
}

type prefilter struct {
	clauses [][]literal
}

// newPrefilter requires each dot- or space-delimited part of a name or
// container to appear verbatim in the source.
func newPrefilter(name, qualified *regexp.Regexp, in string) *prefilter {
	var clauses [][]literal
	if in != "" {
		// Container hints depend on definitions that fail the regex filters.
		tail := in[strings.LastIndexByte(in, '.')+1:]
		var longest string
		for part := range strings.SplitSeq(tail, " ") {
			if len(part) > len(longest) {
				longest = part
			}
		}
		if longest != "" {
			clauses = append(clauses, []literal{{text: longest}})
		}
	} else {
		for _, re := range []*regexp.Regexp{name, qualified} {
			if re == nil {
				continue
			}
			if tree, err := syntax.Parse(re.String(), syntax.Perl); err == nil {
				if clause := requiredLiterals(tree); len(clause) > 0 {
					clauses = append(clauses, clause)
				}
			}
		}
	}
	if len(clauses) == 0 {
		return nil
	}
	return &prefilter{clauses: clauses}
}

func (p *prefilter) admits(src []byte, lower *[]byte) bool {
	var folded []byte
	for _, clause := range p.clauses {
		found := false
		for _, lit := range clause {
			haystack := src
			if lit.fold {
				if folded == nil {
					folded = append((*lower)[:0], src...)
					for i, b := range folded {
						folded[i] = asciiLower(b)
					}
					*lower = folded
				}
				haystack = folded
			}
			if bytes.Contains(haystack, []byte(lit.text)) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func asciiLower(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func requiredLiterals(re *syntax.Regexp) []literal {
	switch re.Op {
	case syntax.OpLiteral:
		return literalRun([]*syntax.Regexp{re})
	case syntax.OpConcat:
		var best []literal
		for i := 0; i < len(re.Sub); {
			j := i
			for j < len(re.Sub) && re.Sub[j].Op == syntax.OpLiteral {
				j++
			}
			if j > i {
				best = betterClause(best, literalRun(re.Sub[i:j]))
			} else {
				best = betterClause(best, requiredLiterals(re.Sub[i]))
				j++
			}
			i = j
		}
		return best
	case syntax.OpCapture, syntax.OpPlus:
		return requiredLiterals(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min > 0 {
			return requiredLiterals(re.Sub[0])
		}
	case syntax.OpAlternate:
		var alternatives []literal
		for _, branch := range re.Sub {
			clause := requiredLiterals(branch)
			if len(clause) == 0 {
				return nil
			}
			alternatives = append(alternatives, clause...)
		}
		return alternatives
	}
	return nil
}

func literalRun(nodes []*syntax.Regexp) []literal {
	var best literal
	var run []byte
	fold := false
	save := func() {
		if len(run) > len(best.text) {
			if fold {
				for i, b := range run {
					run[i] = asciiLower(b)
				}
			}
			best = literal{text: string(run), fold: fold}
		}
		run, fold = run[:0], false
	}
	for _, node := range nodes {
		foldCase := node.Flags&syntax.FoldCase != 0
		for _, r := range node.Rune {
			// Dots and spaces can be synthesized, and regexp decodes invalid bytes as RuneError.
			if r == '.' || r == ' ' || r == utf8.RuneError || !utf8.ValidRune(r) || (foldCase && !asciiFold(r)) {
				save()
				continue
			}
			run = utf8.AppendRune(run, r)
			fold = fold || foldCase
		}
	}
	save()
	if best.text == "" {
		return nil
	}
	return []literal{best}
}

// Non-ASCII fold partners (K/K, s/ſ) end a literal because ASCII lowering misses them.
func asciiFold(r rune) bool {
	if r > unicode.MaxASCII {
		return false
	}
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		if next > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func betterClause(a, b []literal) []literal {
	shortest := func(clause []literal) int {
		if len(clause) == 0 {
			return 0
		}
		n := len(clause[0].text)
		for _, lit := range clause[1:] {
			n = min(n, len(lit.text))
		}
		return n
	}
	aMin, bMin := shortest(a), shortest(b)
	if bMin > aMin || (bMin == aMin && len(b) < len(a)) {
		return b
	}
	return a
}
