package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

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

// clipLine keeps at most limit bytes of line, centred on [start, end) or
// from start when the span is longer, marks each omitted side and returns
// the number of omitted bytes. A line the markers would not shorten is
// returned whole.
func clipLine(line string, start, end, limit int) (string, int) {
	if len(line) <= limit {
		return line, 0
	}
	s := start
	if end-start < limit {
		s = max(start-(limit-(end-start))/2, 0)
	}
	e := s + limit
	if e > len(line) {
		e = len(line)
		s = e - limit
	}
	for range utf8.UTFMax - 1 {
		if s > 0 && !utf8.RuneStart(line[s]) {
			s++
		}
		if e < len(line) && !utf8.RuneStart(line[e]) {
			e--
		}
	}
	var b strings.Builder
	if s > 0 {
		b.WriteString(omittedMarker(s))
	}
	b.WriteString(line[s:e])
	if e < len(line) {
		b.WriteString(omittedMarker(len(line) - e))
	}
	if b.Len() >= len(line) {
		return line, 0
	}
	return b.String(), s + len(line) - e
}

func omittedMarker(n int) string {
	noun := " bytes"
	if n == 1 {
		noun = " byte"
	}
	return "[... " + strconv.Itoa(n) + noun + " omitted (--max-columns 0)]"
}

type clipper struct {
	maxColumns int
	re         *regexp.Regexp
}

func (c clipper) body(line bodyLine) (string, int) {
	if c.maxColumns == 0 || line.row == 0 {
		return line.text, 0
	}
	return clipLine(line.text, 0, 0, c.maxColumns)
}

func (c clipper) match(text string) (string, int) {
	if c.maxColumns == 0 || len(text) <= c.maxColumns {
		return text, 0
	}
	var start, end int
	if loc := c.re.FindStringIndex(text); loc != nil {
		start, end = loc[0], loc[1]
	}
	return clipLine(text, start, end, c.maxColumns)
}

// outputStats describes what a sink wrote. Rows are counted in the order
// they reach the sink; cutAt is the index plus one of the first row that
// was shown heading-only by the budget or not shown, apart from rows inside
// the printed part of a first row written in part, or 0 if there is none.
type outputStats struct {
	shown, incomplete, capped, clipped, cutAt int
	budgetCut                                 bool
}

type sink interface {
	write(defs []result, src []byte)
	finish()
	summary() outputStats
}

// budgetState applies the output budget (0: none) to rows in order: a row
// is written whole while it fits; the first row is written in part when it
// does not; any other row that does not fit switches to heading-only rows,
// written while they fit.
type budgetState struct {
	outputStats
	budget, used, rows   int
	headingOnly, stopped bool
}

func (b *budgetState) finish() {}

func (b *budgetState) summary() outputStats {
	return b.outputStats
}

func (b *budgetState) fits(n int) bool {
	return b.budget == 0 || b.used+n <= b.budget
}

func (b *budgetState) put(out io.Writer, chunk []byte) {
	_, _ = out.Write(chunk)
	b.used += len(chunk)
	b.shown++
}

func (b *budgetState) markCut(row int) {
	b.budgetCut = true
	if b.cutAt == 0 {
		b.cutAt = row + 1
	}
}

// putHeading writes heading for a row that does not fit whole; incomplete
// reports that the row has content the heading leaves out.
func (b *budgetState) putHeading(out io.Writer, heading []byte, row int, incomplete bool) {
	b.headingOnly = true
	b.budgetCut = true
	if !b.fits(len(heading)) {
		b.stopped = true
		b.markCut(row)
		return
	}
	b.put(out, heading)
	if incomplete {
		b.incomplete++
		b.markCut(row)
	}
}

func (b *budgetState) putPart(out io.Writer, chunk []byte) {
	b.put(out, chunk)
	b.incomplete++
	b.budgetCut = true
}

func (b *budgetState) countClipped(omitted bool) {
	if omitted {
		b.clipped++
	}
}

// definitionWriter writes text listings and bodies; insidePartial reports
// that the printed range in this file is that of a first row written in
// part, whose nested rows --skip need not return to.
type definitionWriter struct {
	budgetState
	clipper
	format                       lineFormat
	out                          io.Writer
	body, started, insidePartial bool
	buf                          []byte
	ends                         []int
	clips                        []bool
}

func (w *definitionWriter) write(defs []result, src []byte) {
	format := w.format
	var sourceLines [][]byte
	if w.body {
		sourceLines = bytes.Split(src, []byte("\n"))
	}
	var previousStart, previousEnd int
	var containers containerTracker
	w.insidePartial = false
	for _, d := range defs {
		row := w.rows
		w.rows++
		if w.stopped && w.cutAt > 0 {
			continue
		}
		start, end := format.startLine(*d.Definition), d.EndLine
		content := w.body && (start < previousStart || end > previousEnd)
		if w.stopped {
			if content || !w.insidePartial {
				w.markCut(row)
			}
			continue
		}
		format.containerPrinted = containers.printed(d.Definition)
		w.buf = w.buf[:0]
		if w.body && w.started {
			w.buf = append(w.buf, '\n')
		}
		w.buf = appendLine(w.buf, d.Definition, format)
		heading := len(w.buf)
		var lines []bodyLine
		w.ends, w.clips = w.ends[:0], w.clips[:0]
		if content && !w.headingOnly {
			lines = bodyLines(*d.Definition, format, sourceLines)
			for _, line := range lines {
				if format.numberedBody {
					if line.row != 0 {
						w.buf = strconv.AppendInt(w.buf, int64(line.row), 10)
					}
					w.buf = append(w.buf, '\t')
				}
				text, omitted := w.clipper.body(line)
				w.buf = append(w.buf, text...)
				w.buf = append(w.buf, '\n')
				w.ends = append(w.ends, len(w.buf))
				w.clips = append(w.clips, omitted > 0)
			}
		}
		shown := len(lines)
		switch {
		case !w.headingOnly && w.fits(len(w.buf)):
			w.put(w.out, w.buf)
		case !w.headingOnly && row == 0 && content:
			shown = w.putPartialBody(lines, heading, start, end)
			w.insidePartial = true
		case !w.headingOnly && row == 0:
			w.put(w.out, w.buf)
		case !w.fits(len(w.buf[:heading])) && w.insidePartial && !content:
			w.headingOnly, w.stopped, w.budgetCut = true, true, true
		default:
			w.putHeading(w.out, w.buf[:heading], row, content)
			shown = 0
		}
		if w.stopped {
			continue
		}
		w.started = true
		for _, clipped := range w.clips[:shown] {
			w.countClipped(clipped)
		}
		if shown > 0 {
			previousStart, previousEnd = start, lines[shown-1].end
			w.insidePartial = w.insidePartial && row == 0
		}
	}
}

// putPartialBody writes the leading body lines that fit with a marker for
// the rest and returns how many it wrote.
func (w *definitionWriter) putPartialBody(lines []bodyLine, heading, start, end int) int {
	room := w.budget - w.used
	shown := 0
	for shown < len(lines)-1 && w.ends[shown]+len(w.bodyMarker(lines[shown].end+1, end)) <= room {
		shown++
	}
	from, first := heading, start
	if shown > 0 {
		from, first = w.ends[shown-1], lines[shown-1].end+1
	}
	w.putPart(w.out, append(w.buf[:from], w.bodyMarker(first, end)...))
	return shown
}

func (w *definitionWriter) bodyMarker(first, last int) string {
	prefix := ""
	if w.format.numberedBody {
		prefix = "\t"
	}
	if first == last {
		return fmt.Sprintf("%s... line %d omitted (--no-limit)\n", prefix, first)
	}
	return fmt.Sprintf("%s... lines %d-%d omitted (--no-limit)\n", prefix, first, last)
}

type jsonDefinition struct {
	Kind             definition.Kind `json:"kind"`
	Subkind          string          `json:"subkind"`
	Name             string          `json:"name"`
	Container        *string         `json:"container"`
	QualifiedName    string          `json:"qualified_name"`
	Signature        *string         `json:"signature,omitempty"`
	DeclaredType     string          `json:"declared_type,omitempty"`
	Exported         bool            `json:"exported"`
	Language         string          `json:"language"`
	Path             string          `json:"path"`
	StartLine        int             `json:"start_line"`
	EndLine          int             `json:"end_line"`
	DocStartLine     int             `json:"doc_start_line"`
	Body             *string         `json:"body,omitempty"`
	BodyBytesOmitted int             `json:"body_bytes_omitted,omitempty"`
	BodyLinesOmitted int             `json:"body_lines_omitted,omitempty"`
	Matches          []jsonMatch     `json:"matches,omitempty"`
	MatchesOmitted   int             `json:"matches_omitted,omitempty"`
}

// newJSONDefinition copies the strings of d so that a retained value does
// not keep the file's definitions alive.
func newJSONDefinition(d *definition.Definition, format lineFormat) jsonDefinition {
	j := jsonDefinition{Kind: definition.Kind(strings.Clone(string(d.Kind))), Subkind: strings.Clone(d.Subkind), Name: strings.Clone(d.Name), QualifiedName: strings.Clone(d.QualifiedName()), Exported: d.Exported, Language: strings.Clone(d.Language), Path: strings.Clone(d.Path), StartLine: d.StartLine, EndLine: d.EndLine, DocStartLine: d.DocStartLine}
	if d.Container != "" {
		container := strings.Clone(d.Container)
		j.Container = &container
	}
	if !format.noSignature {
		signature := strings.Clone(d.Signature)
		j.Signature = &signature
		j.DeclaredType = strings.Clone(d.DeclaredType)
	}
	return j
}

type jsonMatch struct {
	match
	TextBytesOmitted int `json:"text_bytes_omitted,omitempty"`
}

type encoder struct {
	enc *json.Encoder
	buf bytes.Buffer
}

func newEncoder() *encoder {
	e := &encoder{}
	e.enc = json.NewEncoder(&e.buf)
	e.enc.SetEscapeHTML(false)
	return e
}

// encode returns the JSON line of v; it is valid until the next call.
func (e *encoder) encode(v any) []byte {
	e.buf.Reset()
	_ = e.enc.Encode(v)
	return e.buf.Bytes()
}

type jsonWriter struct {
	budgetState
	clipper
	*encoder
	format lineFormat
	out    io.Writer
	body   bool
}

func (w *jsonWriter) write(defs []result, src []byte) {
	var sourceLines [][]byte
	if w.body {
		sourceLines = bytes.Split(src, []byte("\n"))
	}
	for _, d := range defs {
		row := w.rows
		w.rows++
		if w.stopped {
			continue
		}
		j := newJSONDefinition(d.Definition, w.format)
		var lines []bodyLine
		var parts []string
		var omitted []int
		if w.body && !w.headingOnly {
			lines = bodyLines(*d.Definition, w.format, sourceLines)
			parts, omitted = make([]string, len(lines)), make([]int, len(lines))
			for i, line := range lines {
				parts[i], omitted[i] = w.clipper.body(line)
			}
			setBody(&j, parts, omitted, len(lines))
		}
		chunk := w.encode(&j)
		switch {
		case !w.headingOnly && w.fits(len(chunk)):
			w.put(w.out, chunk)
			for _, n := range omitted {
				w.countClipped(n > 0)
			}
		case !w.headingOnly && row == 0 && w.body:
			w.putPartialBody(&j, w.format.startLine(*d.Definition), lines, parts, omitted)
		case !w.headingOnly && row == 0:
			w.put(w.out, chunk)
		default:
			j.Body, j.BodyBytesOmitted = nil, 0
			w.putHeading(w.out, w.encode(&j), row, w.body)
		}
	}
}

func setBody(j *jsonDefinition, parts []string, omitted []int, shown int) {
	body := strings.Join(parts[:shown], "\n")
	j.Body = &body
	j.BodyBytesOmitted = 0
	for _, n := range omitted[:shown] {
		j.BodyBytesOmitted += n
	}
}

// putPartialBody writes the longest leading part of the body that fits,
// found by binary search: short of the whole body, every added line grows
// the encoded size.
func (w *jsonWriter) putPartialBody(j *jsonDefinition, start int, lines []bodyLine, parts []string, omitted []int) {
	room := w.budget - w.used
	encode := func(shown int) []byte {
		setBody(j, parts, omitted, shown)
		printed := start - 1
		if shown > 0 {
			printed = lines[shown-1].end
		}
		j.BodyLinesOmitted = j.EndLine - printed
		return w.encode(j)
	}
	high, size := 0, 0
	for high < len(parts)-1 && size+len(parts[high])+1 <= room {
		size += len(parts[high]) + 1
		high++
	}
	low := 0
	for low < high {
		mid := (low + high + 1) / 2
		if len(encode(mid)) <= room {
			low = mid
		} else {
			high = mid - 1
		}
	}
	w.putPart(w.out, encode(low))
	for _, n := range omitted[:low] {
		w.countClipped(n > 0)
	}
}

type shownMatch struct {
	line, omitted, cost int
	text                string
}

// grepRow is one --grep definition ready to write: its heading (the text
// line, or the JSON object without matches) and its leading matches.
// sums[i] is the cost of the first i matches.
type grepRow struct {
	heading   []byte
	object    jsonDefinition
	sameRange bool
	total     int
	matches   []shownMatch
	sums      []int
}

// grepWriter holds rows until finish when a budget applies, so that the
// per-definition cap can be chosen from all of them (docs/spec.md J59);
// without a budget it writes each row at once.
type grepWriter struct {
	budgetState
	clipper
	*encoder
	format                  lineFormat
	out                     io.Writer
	json                    bool
	chunk                   []byte
	pending                 []grepRow
	headings, floor, unkept int
	floorFixed              bool
}

const (
	jsonMatchesKey        = `,"matches":[`
	jsonMatchesOmittedKey = `,"matches_omitted":`
)

func (w *grepWriter) write(defs []result, _ []byte) {
	var shown *result
	var shownDoc bool
	var containers containerTracker
	for i := range defs {
		d := &defs[i]
		r := grepRow{total: len(d.matches)}
		if w.json {
			r.object = newJSONDefinition(d.Definition, w.format)
			r.heading = bytes.Clone(w.encode(&r.object))
		} else {
			format := w.format
			format.containerPrinted = containers.printed(d.Definition)
			// Equal extents receive identical matches, so one copy is enough.
			r.sameRange = shown != nil && shown.DocStartLine == d.DocStartLine && shown.EndLine == d.EndLine
			if !r.sameRange {
				shown = d
				shownDoc = d.matches[0].Line < d.StartLine
			}
			format.doc = format.doc || shownDoc
			r.heading = appendLine(nil, d.Definition, format)
		}
		w.add(r, d.matches)
	}
}

func (w *grepWriter) add(r grepRow, matches []match) {
	if w.budget == 0 {
		w.keep(&r, matches, len(matches), 0)
		w.render(&r, len(matches))
		return
	}
	if len(w.pending) > 0 && w.headings > w.budget {
		w.unkept++
		return
	}
	w.headings += len(r.heading)
	keep := 0
	if !r.sameRange {
		keep = len(matches)
		if w.floorFixed {
			keep = min(keep, minMatchesPerDefinition)
		}
	}
	w.keep(&r, matches, keep, w.budget)
	w.pending = append(w.pending, r)
	if !w.floorFixed {
		w.floor += w.cost(&r, minMatchesPerDefinition)
		if w.floor > w.budget {
			w.floorFixed = true
			for i := range w.pending {
				p := &w.pending[i]
				p.matches = p.matches[:min(len(p.matches), minMatchesPerDefinition)]
				p.sums = p.sums[:len(p.matches)+1]
			}
		}
	}
}

// keep clips up to n leading matches, stopping after the first that takes
// the row past budget (0: no budget).
func (w *grepWriter) keep(r *grepRow, matches []match, n, budget int) {
	r.sums = append(r.sums, 0)
	for _, m := range matches[:n] {
		if budget > 0 && len(r.heading)+r.sums[len(r.sums)-1] > budget {
			break
		}
		sm := shownMatch{line: m.Line}
		sm.text, sm.omitted = w.clipper.match(m.Text)
		if w.json {
			sm.cost = len(w.encode(jsonMatch{match{sm.line, sm.text}, sm.omitted})) - 1
		} else {
			sm.cost = len(strconv.Itoa(sm.line)) + len(sm.text) + 2
		}
		r.matches = append(r.matches, sm)
		r.sums = append(r.sums, r.sums[len(r.sums)-1]+sm.cost)
	}
}

const unaffordable = math.MaxInt / 4

func (w *grepWriter) cost(r *grepRow, c int) int {
	if r.sameRange {
		return len(r.heading)
	}
	shown := min(r.total, c)
	if shown >= len(r.sums) {
		return unaffordable
	}
	size := len(r.heading)
	if w.json {
		if shown > 0 {
			size += len(jsonMatchesKey) + r.sums[shown] + shown
		}
		if r.total > shown {
			size += len(jsonMatchesOmittedKey) + len(strconv.Itoa(r.total-shown))
		}
		return size
	}
	size += r.sums[shown]
	if r.total > shown {
		size += len(moreMatchesMarker(r.total - shown))
	}
	return size
}

func moreMatchesMarker(n int) string {
	noun := "lines"
	if n == 1 {
		noun = "line"
	}
	return fmt.Sprintf("\t... %d more matching %s\n", n, noun)
}

// finish writes the held rows with the largest per-definition cap of at
// least minMatchesPerDefinition that lets all of them fit the budget, or
// with that minimum when none does.
func (w *grepWriter) finish() {
	if w.budget == 0 {
		return
	}
	limit := minMatchesPerDefinition
	if !w.floorFixed {
		highest := limit
		for i := range w.pending {
			highest = max(highest, min(w.pending[i].total, len(w.pending[i].matches)))
		}
		for c := limit + 1; c <= highest; c++ {
			total := 0
			for i := range w.pending {
				total += w.cost(&w.pending[i], c)
			}
			if total <= w.budget {
				limit = c
			}
		}
	}
	for i := range w.pending {
		w.render(&w.pending[i], limit)
	}
	if w.unkept > 0 && !w.stopped {
		w.stopped = true
		w.markCut(w.rows)
	}
	w.pending = nil
}

func (w *grepWriter) render(r *grepRow, limit int) {
	row := w.rows
	w.rows++
	if w.stopped {
		return
	}
	shown := min(r.total, limit)
	if r.sameRange {
		shown = 0
	}
	// Retained matches stop past the budget, so a row needing more cannot fit.
	retained := shown <= len(r.matches)
	var chunk []byte
	if retained {
		chunk = w.grepChunk(r, shown)
	}
	switch {
	case !w.headingOnly && retained && w.fits(len(chunk)):
		w.put(w.out, chunk)
		if !r.sameRange && shown < r.total {
			w.incomplete++
			w.capped++
			w.budgetCut = true
		}
	case !w.headingOnly && row == 0:
		part := 0
		for part+1 < min(shown, len(r.matches)+1) && w.fits(len(w.grepChunk(r, part+1))) {
			part++
		}
		w.putPart(w.out, w.grepChunk(r, part))
		shown = part
	default:
		w.putHeading(w.out, r.heading, row, !r.sameRange)
		shown = 0
	}
	if !w.stopped {
		for _, m := range r.matches[:shown] {
			w.countClipped(m.omitted > 0)
		}
	}
}

// grepChunk returns r written with its first shown matches; it is valid
// until the next call.
func (w *grepWriter) grepChunk(r *grepRow, shown int) []byte {
	if r.sameRange {
		return r.heading
	}
	if w.json {
		r.object.Matches = make([]jsonMatch, shown)
		for i, m := range r.matches[:shown] {
			r.object.Matches[i] = jsonMatch{match{m.line, m.text}, m.omitted}
		}
		r.object.MatchesOmitted = r.total - shown
		chunk := w.encode(&r.object)
		r.object.Matches, r.object.MatchesOmitted = nil, 0
		return chunk
	}
	w.chunk = append(w.chunk[:0], r.heading...)
	for _, m := range r.matches[:shown] {
		w.chunk = strconv.AppendInt(w.chunk, int64(m.line), 10)
		w.chunk = append(w.chunk, '\t')
		w.chunk = append(w.chunk, m.text...)
		w.chunk = append(w.chunk, '\n')
	}
	if r.total > shown {
		w.chunk = append(w.chunk, moreMatchesMarker(r.total-shown)...)
	}
	return w.chunk
}

func newSink(out io.Writer, cfg config) sink {
	state := budgetState{budget: cfg.budget}
	clip := clipper{maxColumns: cfg.maxColumns, re: cfg.opts.grep}
	switch {
	case cfg.opts.grep != nil:
		return &grepWriter{budgetState: state, clipper: clip, encoder: newEncoder(), format: cfg.format, out: out, json: cfg.jsonOutput}
	case cfg.jsonOutput:
		return &jsonWriter{budgetState: state, clipper: clip, encoder: newEncoder(), format: cfg.format, out: out, body: cfg.opts.body}
	default:
		return &definitionWriter{budgetState: state, clipper: clip, format: cfg.format, out: out, body: cfg.opts.body}
	}
}
