package scanner

import (
	"iter"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

type Scanner = scanner.Scanner

func New() *Scanner { return scanner.NewScanner() }

func SkipTrivia(text string, pos int) int { return scanner.SkipTrivia(text, pos) }

func LeadingComments(text string, pos int) iter.Seq[ast.CommentRange] {
	return scanner.GetLeadingCommentRanges(nil, text, pos)
}
