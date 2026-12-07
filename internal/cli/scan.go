package cli

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/walk"
	"maps"
	"math"
	"os"
	"regexp"
	"runtime"
	"sort"
	"sync"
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
	definition.Definition
	matches []match
}

type scanResult struct {
	defs        []result
	syntax      []string
	minified    []string
	notices     []lineNotice
	rangeErrors []lineRangeError
	errs        []error
	sources     map[string][]byte
	inMembers   []string
	inExists    bool
}

type scanFile struct {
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
	for i, d := range defs {
		if byDef[i] != nil {
			out = append(out, result{d, byDef[i]})
		}
	}
	return out
}

type languageInit struct {
	once sync.Once
	err  error
}

// scan parses the plan's files on parallel workers and returns the matching
// definitions in no particular order.
func scan(plan *walk.Plan, cwd string, opts *options, filter walk.Filter) scanResult {
	paths := make(chan scanFile, 64)
	var walkErrs []error
	go func() {
		walkErrs = plan.Walk(opts.selected, filter, func(p string, lines []definition.LineRange) { paths <- scanFile{p, lines} })
		close(paths)
	}()

	inits := make(map[*language]*languageInit, len(languages))
	for _, lang := range languages {
		inits[lang] = &languageInit{}
	}
	workers := runtime.GOMAXPROCS(0)
	results := make([]scanResult, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func(res *scanResult) {
			defer wg.Done()
			extractors := map[*language]extractor{}
			var lower []byte
			defer func() {
				for _, e := range extractors {
					if e != nil {
						e.Close()
					}
				}
			}()
			for file := range paths {
				abs := file.path
				lang := languageFor(abs)
				ex, ok := extractors[lang]
				if !ok {
					init := inits[lang]
					first := false
					init.once.Do(func() { first = true; ex, init.err = lang.new() })
					if init.err != nil {
						if first {
							res.errs = append(res.errs, fmt.Errorf("init %s extractor: %w", lang.exts[0], init.err))
						}
						extractors[lang] = nil
						continue
					}
					if !first {
						var err error
						ex, err = lang.new()
						if err != nil {
							res.errs = append(res.errs, fmt.Errorf("init %s extractor: %w", lang.exts[0], err))
							extractors[lang] = nil
							continue
						}
					}
					extractors[lang] = ex
				}
				if ex == nil {
					continue
				}
				path := displayPath(cwd, abs)
				src, err := os.ReadFile(abs)
				if err != nil {
					res.errs = append(res.errs, err)
					continue
				}
				if opts.prefilter != nil && file.lines == nil && !opts.prefilter.admits(src, &lower) {
					continue
				}
				var matches []match
				if opts.grep != nil {
					matches = matchLines(opts.grep, src)
					// Line-selected files are still parsed to report bad ranges and unenclosed lines.
					if len(matches) == 0 && file.lines == nil {
						continue
					}
				}
				if !opts.includeMinified && lang.skipMinified && !plan.Explicit(abs) && minified(src) {
					res.minified = append(res.minified, path)
					continue
				}
				defs, err := ex.Extract(path, src)
				switch {
				case errors.Is(err, definition.ErrSyntax):
					res.syntax = append(res.syntax, path)
				case err != nil:
					res.errs = append(res.errs, fmt.Errorf("%s: %w", path, err))
					continue
				}
				if opts.in != "" {
					for _, d := range defs {
						if d.Container == opts.in || (d.Kind == definition.Type && d.QualifiedName() == opts.in) {
							res.inExists = true
						}
						if d.Name == opts.in && d.Container != "" {
							res.inMembers = append(res.inMembers, d.Container)
						}
					}
				}
				var filtered []definition.Definition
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
				if opts.grep != nil {
					res.defs = append(res.defs, attribute(filtered, matches)...)
				} else {
					for _, d := range filtered {
						res.defs = append(res.defs, result{Definition: d})
					}
				}
				if opts.body && len(filtered) > 0 {
					if res.sources == nil {
						res.sources = make(map[string][]byte)
					}
					res.sources[path] = src
				}
			}
		}(&results[w])
	}
	wg.Wait()

	var all scanResult
	if opts.body {
		all.sources = make(map[string][]byte)
	}
	for _, r := range results {
		all.defs = append(all.defs, r.defs...)
		all.syntax = append(all.syntax, r.syntax...)
		all.minified = append(all.minified, r.minified...)
		all.notices = append(all.notices, r.notices...)
		all.rangeErrors = append(all.rangeErrors, r.rangeErrors...)
		all.errs = append(all.errs, r.errs...)
		all.inMembers = append(all.inMembers, r.inMembers...)
		all.inExists = all.inExists || r.inExists
		maps.Copy(all.sources, r.sources)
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
