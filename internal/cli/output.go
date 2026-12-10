package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/cedar10bits/zazat/internal/definition"
)

type lineFormat struct {
	long, noSignature, containerKnown, doc, numberedBody, omitPath bool
	containerPrinted                                               bool
}

func (f lineFormat) startLine(d definition.Definition) int {
	if f.doc {
		return d.DocStartLine
	}
	return d.StartLine
}

func appendLine(dst []byte, d *definition.Definition, format lineFormat) []byte {
	if !format.omitPath {
		dst = append(dst, d.Path...)
		dst = append(dst, ':')
	}
	start := format.startLine(*d)
	dst = strconv.AppendInt(dst, int64(start), 10)
	if start != d.EndLine {
		dst = append(dst, '-')
		dst = strconv.AppendInt(dst, int64(d.EndLine), 10)
	}
	dst = append(dst, ' ', ' ')
	if format.noSignature || format.long {
		dst = append(dst, d.Kind...)
		dst = append(dst, ' ', ' ')
		if d.Container != "" {
			dst = append(dst, d.Container...)
			dst = append(dst, '.')
		}
		dst = append(dst, d.Name...)
		if format.noSignature {
			return append(dst, '\n')
		}
		dst = append(dst, ' ', ' ')
	} else if d.Container != "" && !format.containerKnown && !format.containerPrinted && !d.ContainerImplied {
		dst = append(dst, '[')
		dst = append(dst, d.Container...)
		dst = append(dst, ']', ' ')
	}
	dst = append(dst, d.Signature...)
	return append(dst, '\n')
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

type sink interface {
	write(defs []result, src []byte)
	counts() (cut, capped int)
}

type outputState struct {
	format                 lineFormat
	noLimit                bool
	remaining, cut, capped int
	line                   []byte
}

func (s *outputState) counts() (int, int) {
	return s.cut, s.capped
}

type definitionWriter struct {
	outputState
	out           io.Writer
	body, started bool
}

func (w *definitionWriter) write(defs []result, src []byte) {
	out, format, noLimit := w.out, w.format, w.noLimit
	var sourceLines [][]byte
	if w.body {
		sourceLines = bytes.Split(src, []byte("\n"))
	}
	var previousStart, previousEnd int
	var containers containerTracker
	for _, d := range defs {
		if w.body && w.started {
			fmt.Fprintln(out)
		}
		w.started = true
		format.containerPrinted = containers.printed(d.Definition)
		w.line = appendLine(w.line[:0], d.Definition, format)
		_, _ = out.Write(w.line)
		if !w.body {
			continue
		}
		start, end := format.startLine(*d.Definition), d.EndLine
		if start >= previousStart && end <= previousEnd {
			continue
		}
		printedEnd := start - 1
		for _, line := range bodyLines(*d.Definition, format, sourceLines) {
			if !noLimit && w.remaining == 0 {
				w.cut++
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
			w.remaining--
		}
		if printedEnd >= start {
			previousStart, previousEnd = start, printedEnd
		}
	}
}

type matchWriter struct {
	outputState
	out io.Writer
}

func (w *matchWriter) write(defs []result, _ []byte) {
	out, format, noLimit := w.out, w.format, w.noLimit
	var shown *result
	var containers containerTracker
	for i := range defs {
		d := &defs[i]
		format.containerPrinted = containers.printed(d.Definition)
		w.line = appendLine(w.line[:0], d.Definition, format)
		_, _ = out.Write(w.line)
		// Equal extents receive identical matches, so one copy is enough.
		if shown != nil && shown.DocStartLine == d.DocStartLine && shown.EndLine == d.EndLine {
			continue
		}
		shown = d
		show := len(d.matches)
		if !noLimit && show > defaultMatchLimit {
			show = defaultMatchLimit
		}
		omitted := len(d.matches) - show
		if !noLimit && show > w.remaining {
			show = w.remaining
			w.cut++
			shown = nil
		} else if omitted > 0 {
			w.capped++
		}
		for _, m := range d.matches[:show] {
			fmt.Fprintf(out, "%d\t%s\n", m.Line, m.Text)
		}
		w.remaining -= show
		if omitted > 0 && shown != nil {
			noun := "lines"
			if omitted == 1 {
				noun = "line"
			}
			fmt.Fprintf(out, "\t... %d more matching %s\n", omitted, noun)
		}
	}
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

type jsonWriter struct {
	outputState
	enc  *json.Encoder
	body bool
}

func (w *jsonWriter) write(defs []result, src []byte) {
	format, noLimit := w.format, w.noLimit
	var sourceLines [][]byte
	if w.body {
		sourceLines = bytes.Split(src, []byte("\n"))
	}
	for _, d := range defs {
		j := jsonDefinition{Kind: d.Kind, Subkind: d.Subkind, Name: d.Name, QualifiedName: d.QualifiedName(), Exported: d.Exported, Language: d.Language, Path: d.Path, StartLine: d.StartLine, EndLine: d.EndLine, DocStartLine: d.DocStartLine}
		if d.Container != "" {
			j.Container = &d.Container
		}
		if !format.noSignature {
			j.Signature = &d.Signature
			j.DeclaredType = d.DeclaredType
		}
		if w.body {
			lines := bodyLines(*d.Definition, format, sourceLines)
			if noLimit || len(lines) <= w.remaining {
				parts := make([]string, len(lines))
				for i, line := range lines {
					parts[i] = line.text
				}
				body := strings.Join(parts, "\n")
				j.Body = &body
				w.remaining -= len(lines)
			} else {
				w.cut++
			}
		}
		matches := d.matches
		omitted := 0
		if !noLimit && len(matches) > defaultMatchLimit {
			omitted = len(matches) - defaultMatchLimit
			matches = matches[:defaultMatchLimit]
		}
		if n := len(matches); noLimit || n <= w.remaining {
			j.Matches = matches
			j.MatchesOmitted = omitted
			w.remaining -= n
			if omitted > 0 {
				w.capped++
			}
		} else {
			w.cut++
		}
		_ = w.enc.Encode(j)
	}
}

func newSink(out io.Writer, cfg config) sink {
	state := outputState{format: cfg.format, noLimit: cfg.noLimit, remaining: defaultBodyLimit}
	switch {
	case cfg.jsonOutput:
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		return &jsonWriter{outputState: state, enc: enc, body: cfg.opts.body}
	case cfg.opts.grep != nil:
		return &matchWriter{outputState: state, out: out}
	default:
		return &definitionWriter{outputState: state, out: out, body: cfg.opts.body}
	}
}
