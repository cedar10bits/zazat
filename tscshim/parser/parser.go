package parser

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

type ScriptKind = core.ScriptKind

const (
	TS  = core.ScriptKindTS
	TSX = core.ScriptKindTSX
	JS  = core.ScriptKindJS
)

func Parse(path, text string, kind ScriptKind) *ast.SourceFile {
	name := tspath.ToRootedFilePath(path, "/")
	return parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: name, PathKey: tspath.PathKey(name)}, text, kind)
}
