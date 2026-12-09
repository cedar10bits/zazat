package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/walk"
)

type lineNotice struct {
	path  string
	lines definition.LineRange
}

type lineRangeError struct {
	path        string
	line, count int
}

type match struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

// result is a definition to print; matches is set only with --grep.
type result struct {
	*definition.Definition
	matches []match
}

type scanResult struct {
	syntax      []string
	minified    []string
	notices     []lineNotice
	rangeErrors []lineRangeError
	errs        []error
	inMembers   []string
	inExists    bool
}

type scanFile struct {
	abs   string
	path  string
	lines []definition.LineRange
}

const minifiedLineBytes = 1000

func lineCount(src []byte) int {
	count := bytes.Count(src, []byte("\n"))
	if len(src) > 0 && src[len(src)-1] != '\n' {
		count++
	}
	return count
}

func minified(src []byte) bool {
	return len(src) > 0 && len(src)/lineCount(src) >= minifiedLineBytes
}

func selectEnclosing(defs []definition.Definition, ranges []definition.LineRange, path string, src []byte) ([]definition.Definition, []lineNotice, []lineRangeError) {
	selected := make([]bool, len(defs))
	count := lineCount(src)
	var notices []lineNotice
	var rangeErrors []lineRangeError
	for _, r := range ranges {
		if r.End > count {
			rangeErrors = append(rangeErrors, lineRangeError{path, r.End, count})
			continue
		}
		indexes := innermost(defs, r.Start, r.End)
		if len(indexes) == 0 {
			notices = append(notices, lineNotice{path, r})
		}
		for _, i := range indexes {
			selected[i] = true
		}
	}
	var out []definition.Definition
	for i, d := range defs {
		if selected[i] {
			out = append(out, d)
		}
	}
	return out, notices, rangeErrors
}

// innermost returns the indexes of the smallest definitions whose
// DocStartLine..EndLine covers lines start to end, including all ties.
func innermost(defs []definition.Definition, start, end int) []int {
	best := math.MaxInt
	var indexes []int
	for i, d := range defs {
		if d.DocStartLine <= start && d.EndLine >= end {
			size := d.EndLine - d.DocStartLine
			if size < best {
				best = size
				indexes = nil
			}
			if size == best {
				indexes = append(indexes, i)
			}
		}
	}
	return indexes
}

func matchLines(re *regexp.Regexp, src []byte) []match {
	var matches []match
	lines := bytes.Split(src, []byte("\n"))
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		line = bytes.TrimSuffix(line, []byte("\r"))
		if re.Match(line) {
			matches = append(matches, match{i + 1, string(line)})
		}
	}
	return matches
}

// attribute assigns each matching line to its innermost definitions and
// returns the definitions that received any.
func attribute(defs []definition.Definition, matches []match) []result {
	byDef := make([][]match, len(defs))
	for _, m := range matches {
		for _, i := range innermost(defs, m.Line, m.Line) {
			byDef[i] = append(byDef[i], m)
		}
	}
	var out []result
	for i := range defs {
		if byDef[i] != nil {
			out = append(out, result{&defs[i], byDef[i]})
		}
	}
	return out
}

func enumerate(plan *walk.Plan, cwd string, opts *options, filter walk.Filter) ([]scanFile, []error) {
	var files []scanFile
	errs := plan.Walk(opts.selected, filter, func(abs string, lines []definition.LineRange) {
		files = append(files, scanFile{abs, displayPath(cwd, abs), lines})
	})
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	return files, errs
}

type scannedFile struct {
	defs []result
	src  []byte
}

// scan calls emit once per file with matching results, in display-path order.
// The returned scanResult contains only scan metadata.
func scan(plan *walk.Plan, cwd string, opts *options, filter walk.Filter, emit func([]result, []byte)) scanResult {
	files, walkErrs := enumerate(plan, cwd, opts, filter)
	workers := runtime.GOMAXPROCS(0)
	type workerState struct {
		scanResult
		extractors map[*language]definition.Extractor
		lower      []byte
		readBuffer []byte
	}
	states := make([]workerState, min(workers, len(files)))
	const windowPerWorker = 64
	ordered(len(files), workers, windowPerWorker*workers, func(worker, i int) scannedFile {
		state := &states[worker]
		res := &state.scanResult
		if state.extractors == nil {
			state.extractors = make(map[*language]definition.Extractor)
		}
		file := files[i]
		abs := file.abs
		lang := languageFor(abs)
		ex, ok := state.extractors[lang]
		if !ok {
			ex = lang.new()
			state.extractors[lang] = ex
		}
		path := file.path
		src, err := readFile(abs, state.readBuffer)
		if len(src) > definition.ScratchSourceLimit {
			state.readBuffer = nil
		} else if src != nil {
			state.readBuffer = src[:0]
		}
		if err != nil {
			res.errs = append(res.errs, err)
			return scannedFile{}
		}
		if opts.prefilter != nil && file.lines == nil && !opts.prefilter.admits(src, &state.lower) {
			return scannedFile{}
		}
		var matches []match
		if opts.grep != nil {
			matches = matchLines(opts.grep, src)
			// Line-selected files are still parsed to report bad ranges and unenclosed lines.
			if len(matches) == 0 && file.lines == nil {
				return scannedFile{}
			}
		}
		if !opts.includeMinified && lang.skipMinified && !plan.Explicit(abs) && minified(src) {
			res.minified = append(res.minified, path)
			return scannedFile{}
		}
		defs, err := ex.Extract(path, src)
		switch {
		case errors.Is(err, definition.ErrSyntax):
			res.syntax = append(res.syntax, path)
		case err != nil:
			res.errs = append(res.errs, fmt.Errorf("%s: %w", path, err))
			return scannedFile{}
		}
		if opts.in != "" {
			for _, d := range defs {
				if d.Container == opts.in || (d.Kind == definition.Type && d.QualifiedName() == opts.in) {
					res.inExists = true
				}
				if d.Name == opts.in && d.Container != "" {
					res.inMembers = append(res.inMembers, strings.Clone(d.Container))
				}
			}
		}
		filtered := defs[:0]
		for _, d := range defs {
			if opts.match(d) {
				filtered = append(filtered, d)
			}
		}
		if file.lines != nil {
			selected, notices, rangeErrors := selectEnclosing(filtered, file.lines, path, src)
			filtered = selected
			res.notices = append(res.notices, notices...)
			res.rangeErrors = append(res.rangeErrors, rangeErrors...)
		}
		var out []result
		if opts.grep != nil {
			out = attribute(filtered, matches)
		} else if len(filtered) > 0 {
			out = make([]result, len(filtered))
			for i := range filtered {
				out[i] = result{Definition: &filtered[i]}
			}
		}
		sortResults(out)
		if opts.body && len(out) > 0 {
			src = bytes.Clone(src)
		} else {
			src = nil
		}
		return scannedFile{out, src}
	}, func(file scannedFile) {
		if len(file.defs) != 0 {
			emit(file.defs, file.src)
		}
	})

	var all scanResult
	for _, state := range states {
		r := state.scanResult
		all.syntax = append(all.syntax, r.syntax...)
		all.minified = append(all.minified, r.minified...)
		all.notices = append(all.notices, r.notices...)
		all.rangeErrors = append(all.rangeErrors, r.rangeErrors...)
		all.errs = append(all.errs, r.errs...)
		all.inMembers = append(all.inMembers, r.inMembers...)
		all.inExists = all.inExists || r.inExists
	}
	all.errs = append(all.errs, walkErrs...)
	return all
}

func sortResults(defs []result) {
	sort.SliceStable(defs, func(i, j int) bool {
		if defs[i].Path != defs[j].Path {
			return defs[i].Path < defs[j].Path
		}
		return defs[i].StartLine < defs[j].StartLine
	})
}

func readFile(name string, buf []byte) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var statSize int64
	if info, err := f.Stat(); err == nil {
		statSize = info.Size()
	}
	var size int
	if int64(int(statSize)) == statSize {
		size = int(statSize)
	}
	const minBuf = 512
	data := slices.Grow(buf[:0], max(size+1, minBuf))
	for {
		n, err := f.Read(data[len(data):cap(data)])
		data = data[:len(data)+n]
		if err == io.EOF {
			return data, nil
		}
		if err != nil {
			return data, err
		}
		remaining := cap(data) - len(data)
		if remaining == 0 || statSize == 0 && remaining < minBuf {
			data = slices.Grow(data, minBuf)
		}
	}
}
