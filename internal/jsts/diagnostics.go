package jsts

import (
	"path/filepath"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
)

const (
	legacyOctalLiteral = 1121
	octalEscape        = 1487
)

func (f *source) hasSyntaxError(diagnostics []*ast.Diagnostic) bool {
	if len(diagnostics) == 0 {
		return false
	}
	ext := filepath.Ext(f.path)
	if f.x.kind != parser.JS || (ext != ".js" && ext != ".cjs") {
		return true
	}
	for _, d := range diagnostics {
		switch d.Code() {
		case legacyOctalLiteral, octalEscape:
		default:
			return true
		}
	}
	return false
}
