package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/cedar10bits/zazat/internal/definition"
	"io"
	"strings"
)

type lineFormat struct {
	long, noSignature, containerKnown, doc, numberedBody bool
}

func (f lineFormat) startLine(d definition.Definition) int {
	if f.doc {
		return d.DocStartLine
	}
	return d.StartLine
}

func formatLine(d definition.Definition, format lineFormat) string {
	location := fmt.Sprintf("%s:%d-%d", d.Path, format.startLine(d), d.EndLine)
	if format.noSignature {
		return fmt.Sprintf("%s  %s  %s", location, d.Kind, d.QualifiedName())
	}
	if format.long {
		return fmt.Sprintf("%s  %s  %s  %s", location, d.Kind, d.QualifiedName(), d.Signature)
	}
	if d.Container != "" && !format.containerKnown && !d.ContainerInSignature {
		return fmt.Sprintf("%s  [%s] %s", location, d.Container, d.Signature)
	}
	return location + "  " + d.Signature
}

type bodyLine struct {
	text     string
	row, end int
}

func bodyLines(d definition.Definition, format lineFormat, source [][]byte) []bodyLine {
	var lines []bodyLine
	docstrings := d.Docstrings
	if format.doc {
		docstrings = nil
	}
	for row := format.startLine(d); row <= d.EndLine; {
		if len(docstrings) > 0 && docstrings[0].Start == row {
			r := docstrings[0]
			docstrings = docstrings[1:]
			previous := bytes.TrimSuffix(source[row-2], []byte("\r"))
			indent := previous[:len(previous)-len(bytes.TrimLeft(previous, " \t"))]
			lines = append(lines, bodyLine{fmt.Sprintf("%s... docstring lines %d-%d omitted (--doc)", indent, r.Start, r.End), 0, r.End})
			row = r.End + 1
		} else {
			lines = append(lines, bodyLine{string(bytes.TrimSuffix(source[row-1], []byte("\r"))), row, row})
			row++
		}
	}
	return lines
}

func writeDefinitions(out io.Writer, defs []result, format lineFormat, sources map[string][]byte, noLimit bool) int {
	var path string
	var sourceLines [][]byte
	var previousStart, previousEnd int
	remaining, cut := defaultBodyLimit, 0
	for i, d := range defs {
		if sources != nil && i > 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintln(out, formatLine(d.Definition, format))
		if sources == nil {
			continue
		}
		if d.Path != path {
			path = d.Path
			sourceLines = bytes.Split(sources[path], []byte("\n"))
			previousStart, previousEnd = 0, 0
		}
		start, end := format.startLine(d.Definition), d.EndLine
		if start >= previousStart && end <= previousEnd {
			continue
		}
		printedEnd := start - 1
		for _, line := range bodyLines(d.Definition, format, sourceLines) {
			if !noLimit && remaining == 0 {
				cut++
				break
			}
			if format.numberedBody {
				if line.row != 0 {
					fmt.Fprintf(out, "%d", line.row)
				}
				fmt.Fprint(out, "\t")
			}
			fmt.Fprintln(out, line.text)
			printedEnd = line.end
			remaining--
		}
		if printedEnd >= start {
			previousStart, previousEnd = start, printedEnd
		}
	}
	return cut
}

func writeMatches(out io.Writer, defs []result, format lineFormat, noLimit bool) (cut, capped int) {
	remaining := defaultBodyLimit
	var shown *result
	for i := range defs {
		d := &defs[i]
		fmt.Fprintln(out, formatLine(d.Definition, format))
		// Equal extents receive identical matches, so one copy is enough.
		if shown != nil && shown.Path == d.Path && shown.DocStartLine == d.DocStartLine && shown.EndLine == d.EndLine {
			continue
		}
		shown = d
		show := len(d.matches)
		if !noLimit && show > defaultMatchLimit {
			show = defaultMatchLimit
		}
		omitted := len(d.matches) - show
		if !noLimit && show > remaining {
			show = remaining
			cut++
			shown = nil
		} else if omitted > 0 {
			capped++
		}
		for _, m := range d.matches[:show] {
			fmt.Fprintf(out, "%d\t%s\n", m.Line, m.Text)
		}
		remaining -= show
		if omitted > 0 && shown != nil {
			noun := "lines"
			if omitted == 1 {
				noun = "line"
			}
			fmt.Fprintf(out, "\t... %d more matching %s\n", omitted, noun)
		}
	}
	return cut, capped
}

type jsonDefinition struct {
	Kind           definition.Kind `json:"kind"`
	Subkind        string          `json:"subkind"`
	Name           string          `json:"name"`
	Container      *string         `json:"container"`
	QualifiedName  string          `json:"qualified_name"`
	Signature      *string         `json:"signature,omitempty"`
	DeclaredType   string          `json:"declared_type,omitempty"`
	Exported       bool            `json:"exported"`
	Language       string          `json:"language"`
	Path           string          `json:"path"`
	StartLine      int             `json:"start_line"`
	EndLine        int             `json:"end_line"`
	DocStartLine   int             `json:"doc_start_line"`
	Body           *string         `json:"body,omitempty"`
	Matches        []match         `json:"matches,omitempty"`
	MatchesOmitted int             `json:"matches_omitted,omitempty"`
}

func writeJSON(out io.Writer, defs []result, format lineFormat, sources map[string][]byte, noLimit bool) (cut, capped int) {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	remaining := defaultBodyLimit
	var path string
	var sourceLines [][]byte
	for _, d := range defs {
		j := jsonDefinition{Kind: d.Kind, Subkind: d.Subkind, Name: d.Name, QualifiedName: d.QualifiedName(), Exported: d.Exported, Language: d.Language, Path: d.Path, StartLine: d.StartLine, EndLine: d.EndLine, DocStartLine: d.DocStartLine}
		if d.Container != "" {
			j.Container = &d.Container
		}
		if !format.noSignature {
			j.Signature = &d.Signature
			j.DeclaredType = d.DeclaredType
		}
		if sources != nil {
			if path != d.Path {
				path = d.Path
				sourceLines = bytes.Split(sources[path], []byte("\n"))
			}
			lines := bodyLines(d.Definition, format, sourceLines)
			if noLimit || len(lines) <= remaining {
				parts := make([]string, len(lines))
				for i, line := range lines {
					parts[i] = line.text
				}
				body := strings.Join(parts, "\n")
				j.Body = &body
				remaining -= len(lines)
			} else {
				cut++
			}
		}
		matches := d.matches
		omitted := 0
		if !noLimit && len(matches) > defaultMatchLimit {
			omitted = len(matches) - defaultMatchLimit
			matches = matches[:defaultMatchLimit]
		}
		if n := len(matches); noLimit || n <= remaining {
			j.Matches = matches
			j.MatchesOmitted = omitted
			remaining -= n
			if omitted > 0 {
				capped++
			}
		} else {
			cut++
		}
		_ = enc.Encode(j)
	}
	return cut, capped
}

func writeOutput(out io.Writer, defs []result, cfg config, sources map[string][]byte) (int, int) {
	switch {
	case cfg.jsonOutput:
		return writeJSON(out, defs, cfg.format, sources, cfg.noLimit)
	case cfg.opts.grep != nil:
		return writeMatches(out, defs, cfg.format, cfg.noLimit)
	default:
		return writeDefinitions(out, defs, cfg.format, sources, cfg.noLimit), 0
	}
}
