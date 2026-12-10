package markdown

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

type Extractor struct{}

func New() *Extractor { return &Extractor{} }

type headingParser struct {
	parser.BlockParser
	offsets map[ast.Node]int
}

func (p *headingParser) Open(parent ast.Node, reader text.Reader, context parser.Context) (ast.Node, parser.State) {
	_, segment := reader.PeekLine()
	node, state := p.BlockParser.Open(parent, reader, context)
	if node != nil {
		p.offsets[node] = segment.Start
	}
	return node, state
}

func (x *Extractor) Extract(path string, src []byte) (defs []definition.Definition, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			defs, err = nil, fmt.Errorf("parse failed: %v", failure)
		}
	}()
	source := withoutFrontMatter(bytes.TrimPrefix(src, []byte("\uFEFF")))
	offsets := make(map[ast.Node]int)
	blocks := parser.DefaultBlockParsers()
	for i := range blocks {
		// Goldmark assigns priority 600 to its default ATX heading parser.
		if _, ok := blocks[i].Value.(parser.BlockParser); ok && blocks[i].Priority == 600 {
			blocks[i].Value = &headingParser{BlockParser: blocks[i].Value.(parser.BlockParser), offsets: offsets}
		}
	}
	p := parser.NewParser(parser.WithBlockParsers(blocks...), parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))
	doc := p.Parse(text.NewReader(source))
	last := bytes.Count(src, []byte("\n"))
	if len(src) > 0 && src[len(src)-1] != '\n' {
		last++
	}
	type section struct {
		level, index int
		name         string
	}
	var stack []section
	var containers []int
	h1Index, h1Count := -1, 0
	line, pos := 1, 0
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok {
			continue
		}
		off, exists := offsets[n]
		if !exists && h.Lines().Len() > 0 {
			off = h.Lines().At(0).Start
		}
		line += bytes.Count(source[pos:off], []byte("\n"))
		pos = off
		end := line - 1
		for len(stack) > 0 && stack[len(stack)-1].level >= h.Level {
			s := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if s.index >= 0 {
				defs[s.index].EndLine = end
			}
		}
		var parts []string
		for i := 0; i < h.Lines().Len(); i++ {
			seg := h.Lines().At(i)
			parts = append(parts, strings.TrimSpace(string(seg.Value(source))))
		}
		name := strings.TrimSpace(strings.Join(parts, " "))
		container := ""
		containerIndex := -1
		for _, s := range slices.Backward(stack) {
			if s.name != "" {
				container = s.name
				containerIndex = s.index
				break
			}
		}
		index := -1
		if name != "" {
			index = len(defs)
			defs = append(defs, definition.Definition{Kind: definition.Heading, Subkind: fmt.Sprintf("h%d", h.Level), Name: name, Container: container, Signature: strings.Repeat("#", h.Level) + " " + name, Exported: true, Language: "markdown", Path: path, StartLine: line, DocStartLine: line, EndLine: last})
			containers = append(containers, containerIndex)
			if h.Level == 1 {
				h1Index, h1Count = index, h1Count+1
			}
		}
		if index < 0 {
			name = ""
		}
		stack = append(stack, section{h.Level, index, name})
	}
	if h1Count == 1 {
		for i, parent := range containers {
			defs[i].ContainerImplied = parent == h1Index
		}
	}
	return defs, nil
}

func withoutFrontMatter(src []byte) []byte {
	lines := bytes.SplitAfter(src, []byte("\n"))
	first := string(bytes.TrimSuffix(bytes.TrimSuffix(lines[0], []byte("\n")), []byte("\r")))
	if first != "---" && first != "+++" {
		return src
	}
	end := 0
	for i := 1; i < len(lines); i++ {
		s := string(bytes.TrimSuffix(bytes.TrimSuffix(lines[i], []byte("\n")), []byte("\r")))
		if s == first || first == "---" && s == "..." {
			for j := 0; j <= i; j++ {
				end += len(lines[j])
			}
			break
		}
	}
	if end == 0 {
		return src
	}
	result := bytes.Clone(src)
	for i := 0; i < end; i++ {
		if result[i] != '\n' && result[i] != '\r' {
			result[i] = ' '
		}
	}
	return result
}
