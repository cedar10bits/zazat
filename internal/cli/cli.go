// Package cli implements the zazat command line.
package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/pflag"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/golang"
	"github.com/cedar10bits/zazat/internal/jsts"
	"github.com/cedar10bits/zazat/internal/python"
	"github.com/cedar10bits/zazat/internal/walk"
)

var version string

func resolveVersion(injected string, info *debug.BuildInfo, ok bool) string {
	if injected != "" {
		return injected
	}
	if ok && info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "(devel)"
}

const defaultLimit = 200
const defaultBodyLimit = 1000
const defaultMatchLimit = 10
const defaultGrepLimit = 50

type extractor interface {
	definition.Extractor
	Close()
}

// language is one grammar; name is the `language` output value. A language
// may span several rows when its extensions need different grammars.
type language struct {
	name string
	exts []string
	new  func() (extractor, error)
}

// languages is the single extension table; it also decides which explicitly
// named files are supported.
var languages = []*language{
	{name: "go", exts: []string{".go"}, new: func() (extractor, error) { return golang.New() }},
	{name: "python", exts: []string{".py", ".pyi"}, new: func() (extractor, error) { return python.New() }},
	{name: "typescript", exts: []string{".ts", ".mts", ".cts"}, new: func() (extractor, error) { return jsts.NewTypeScript() }},
	{name: "typescript", exts: []string{".tsx"}, new: func() (extractor, error) { return jsts.NewTSX() }},
	{name: "javascript", exts: []string{".js", ".jsx", ".mjs", ".cjs"}, new: func() (extractor, error) { return jsts.NewJavaScript() }},
}

var languageAliases = map[string]string{"py": "python", "ts": "typescript", "js": "javascript"}

func languageNames() string {
	var names []string
	seen := map[string]bool{}
	for _, l := range languages {
		if seen[l.name] {
			continue
		}
		seen[l.name] = true
		var n strings.Builder
		n.WriteString(l.name)
		var aliases []string
		for alias, target := range languageAliases {
			if target == l.name {
				aliases = append(aliases, alias)
			}
		}
		sort.Strings(aliases)
		for _, alias := range aliases {
			n.WriteString(" (" + alias + ")")
		}
		names = append(names, n.String())
	}
	return strings.Join(names, ", ")
}

func parseLanguage(s string) (string, error) {
	if target, ok := languageAliases[s]; ok {
		return target, nil
	}
	for _, l := range languages {
		if l.name == s {
			return s, nil
		}
	}
	return "", fmt.Errorf("invalid language %q (valid: %s)", s, languageNames())
}

func languageFor(path string) *language {
	ext := filepath.Ext(path)
	for _, l := range languages {
		if slices.Contains(l.exts, ext) {
			return l
		}
	}
	return nil
}

func supported(path string) bool { return languageFor(path) != nil }

type options struct {
	langs     map[string]bool
	kinds     map[definition.Kind]bool
	name      *regexp.Regexp
	qualified *regexp.Regexp
	sig       *regexp.Regexp
	grep      *regexp.Regexp
	in        string
	exported  bool
	body      bool
}

func (o *options) selected(path string) bool {
	l := languageFor(path)
	return l != nil && (len(o.langs) == 0 || o.langs[l.name])
}

func (o *options) match(d definition.Definition) bool {
	if len(o.kinds) > 0 && !o.kinds[d.Kind] {
		return false
	}
	if len(o.kinds) == 0 && o.in == "" && d.Kind == definition.Field {
		return false
	}
	if o.exported && !d.Exported {
		return false
	}
	if o.in != "" && d.Container != o.in {
		return false
	}
	if o.name != nil && !o.name.MatchString(d.Name) {
		return false
	}
	if o.qualified != nil && !o.qualified.MatchString(d.QualifiedName()) {
		return false
	}
	if o.sig != nil && !o.sig.MatchString(d.Signature) {
		return false
	}
	return true
}

func helpText() string {
	return `zazat - list and search source definitions

Usage: zazat [PATH[:LINE[-END]]...] [OPTIONS]

PATH is a file or directory (default "."); append :LINE[-END] to select a range.
Directories are walked recursively, skipping hidden entries and .gitignore matches.
Output is one definition per line:
  path:start-end  [container] signature
start is the declaration line (decorators included); --doc moves it to the doc comment.
Container is omitted if absent or known from --in or the signature.

Options:
  -k, --kind LIST        filter by kind, comma-separated: ` + definition.KindNames() + `
                         fields are hidden by default; use -k field
      --sig REGEX        regexp matched against the signature
  -g, --glob GLOB        path glob; '!...' excludes (repeatable)
      --max-depth N      maximum depth (1: direct children only)
      --hidden           also walk hidden files and directories (.git is always skipped)
      --json             JSON Lines output; use --no-limit with jq
      --name REGEX       regexp matched against the name
  -Q, --qualified REGEX  regexp matched against the qualified name (Type.method)
      --in TYPE          exact container type, e.g. User or Outer.Inner; shows all kinds unless -k is set
      --long             include kind and qualified name with the signature
      --no-signature     show kind and qualified name without the signature
  -i, --ignore-case      make --name, -Q, --sig and --grep case-insensitive
      --exported         only exported definitions
      --lang LIST        filter by language, comma-separated: ` + languageNames() + `
      --doc              start ranges at the leading doc comment and print docstrings in full
      --body             print each definition's source below its line (` + strconv.Itoa(defaultBodyLimit) + ` lines max)
      --numbered-body    print each definition's source with line numbers (implies --body)
      --grep REGEX       print matching source lines, numbered, under their innermost definition
                         (` + strconv.Itoa(defaultMatchLimit) + ` lines per definition, ` + strconv.Itoa(defaultBodyLimit) + ` lines max; lines outside every listed definition are not printed)
                         body flags are ignored with a notice
      --limit N          maximum number of definitions, 1 or more (default ` + strconv.Itoa(defaultLimit) + `; ` + strconv.Itoa(defaultGrepLimit) + ` with --grep)
      --no-limit         remove the definition, body and matching-line limits
  -h, --help             show this help
      --version          show the version

Examples:
  zazat cli.go:120 --body                    definition containing line 120
  zazat src/ --grep 'ctx\.Done'               definitions using ctx.Done, with matching lines
  zazat --in User -k method                   methods of type User
  zazat -k function --name '^Parse' --body .  functions starting with Parse, with source
`
}

// Run executes zazat and returns its exit code. cwd must be an absolute path.
func Run(args []string, cwd string, stdout, stderr io.Writer) int {
	fs := pflag.NewFlagSet("zazat", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	kinds := fs.StringSliceP("kind", "k", nil, "filter by kind, comma-separated: "+definition.KindNames())
	sig := fs.String("sig", "", "signature regexp")
	globs := fs.StringArrayP("glob", "g", nil, "path glob")
	maxDepth := fs.Int("max-depth", -1, "maximum depth")
	hidden := fs.Bool("hidden", false, "walk hidden entries")
	jsonOutput := fs.Bool("json", false, "JSON Lines")
	grep := fs.String("grep", "", "regexp matched against source lines")
	name := fs.String("name", "", "regexp matched against the name")
	qualified := fs.StringP("qualified", "Q", "", "regexp matched against the qualified name (Type.method)")
	in := fs.String("in", "", "exact container type, e.g. User or Outer.Inner; shows all kinds unless -k is set")
	long := fs.Bool("long", false, "include kind and qualified name with the signature")
	noSignature := fs.Bool("no-signature", false, "show kind and qualified name without the signature")
	ignoreCase := fs.BoolP("ignore-case", "i", false, "make --name, -Q, --sig and --grep case-insensitive")
	exported := fs.Bool("exported", false, "only exported definitions")
	langs := fs.StringSlice("lang", nil, "filter by language, comma-separated: "+languageNames())
	doc := fs.Bool("doc", false, "start ranges at the leading doc comment and print docstrings in full")
	body := fs.Bool("body", false, "print each definition's source below its line")
	numberedBody := fs.Bool("numbered-body", false, "print each definition's source with line numbers (implies --body)")
	limit := fs.Int("limit", defaultLimit, "maximum number of definitions, 1 or more")
	showVersion := fs.Bool("version", false, "show the version")
	noLimit := fs.Bool("no-limit", false, "remove the definition, body and matching-line limits")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			fmt.Fprint(stdout, helpText())
			return 0
		}
		fmt.Fprintf(stderr, "zazat: %v\n", err)
		return 2
	}

	if *showVersion {
		info, ok := debug.ReadBuildInfo()
		fmt.Fprintf(stdout, "zazat %s\n", resolveVersion(version, info, ok))
		return 0
	}

	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "zazat: "+format+"\n", a...)
		return 2
	}

	if fs.Changed("limit") {
		if *noLimit {
			return fail("--limit and --no-limit cannot be used together")
		}
		switch {
		case *limit == 0:
			return fail("--limit must be 1 or more; use --no-limit to remove the limit")
		case *limit < 0:
			return fail("--limit must be 1 or more")
		}
	}

	if fs.Changed("max-depth") && *maxDepth < 0 {
		return fail("--max-depth must be non-negative")
	}
	filter, err := walk.NewFilter(*maxDepth, *globs, *hidden)
	if err != nil {
		return fail("%v", err)
	}
	if fs.Changed("kind") && len(*kinds) == 0 {
		_, err := definition.ParseKind("")
		return fail("%v", err)
	}
	if fs.Changed("lang") && len(*langs) == 0 {
		_, err := parseLanguage("")
		return fail("%v", err)
	}
	opts := &options{in: *in, exported: *exported, body: *body || *numberedBody}
	grepBodyNotice := false
	if fs.Changed("grep") {
		if *grep == "" {
			return fail("--grep requires a non-empty regexp")
		}
		grepBodyNotice = opts.body
		opts.body = false
	}
	if len(*kinds) > 0 {
		opts.kinds = map[definition.Kind]bool{}
		for _, s := range *kinds {
			k, err := definition.ParseKind(s)
			if err != nil {
				return fail("%v", err)
			}
			opts.kinds[k] = true
		}
	}
	if len(*langs) > 0 {
		opts.langs = map[string]bool{}
		for _, s := range *langs {
			l, err := parseLanguage(s)
			if err != nil {
				return fail("%v", err)
			}
			opts.langs[l] = true
		}
	}
	if opts.sig, err = compile("--sig", *sig, *ignoreCase); err != nil {
		return fail("%v", err)
	}
	if opts.name, err = compile("--name", *name, *ignoreCase); err != nil {
		return fail("%v", err)
	}
	if opts.qualified, err = compile("--qualified", *qualified, *ignoreCase); err != nil {
		return fail("%v", err)
	}

	if opts.grep, err = compile("--grep", *grep, *ignoreCase); err != nil {
		return fail("%v", err)
	}
	if opts.grep != nil && !fs.Changed("limit") {
		*limit = defaultGrepLimit
	}

	plan, argErrs := walk.Prepare(cwd, fs.Args(), supported)
	if argErrs != nil {
		missing := false
		for _, e := range argErrs {
			arg := displayPath(cwd, e.Arg)
			if e.Input != "" {
				arg = e.Input
			}
			fmt.Fprintf(stderr, "zazat: %s: %v\n", arg, e.Err)
			missing = missing || e.Missing
		}
		if missing {
			fmt.Fprintln(stderr, "zazat: to search by name, use --name REGEX")
		}
		return 2
	}

	res := scan(plan, cwd, opts, filter)
	defs := res.defs
	sort.SliceStable(defs, func(i, j int) bool {
		if defs[i].Path != defs[j].Path {
			return defs[i].Path < defs[j].Path
		}
		return defs[i].StartLine < defs[j].StartLine
	})

	total := len(defs)
	ambiguity := ambiguityNotice(defs, opts)
	if !*noLimit && total > *limit {
		defs = defs[:*limit]
	}
	out := bufio.NewWriter(stdout)
	format := lineFormat{long: *long, noSignature: *noSignature, containerKnown: opts.in != "", doc: *doc, numberedBody: *numberedBody}
	cut, capped := 0, 0
	switch {
	case *jsonOutput:
		cut, capped = writeJSON(out, defs, format, res.sources, *noLimit)
	case opts.grep != nil:
		cut, capped = writeMatches(out, defs, format, *noLimit)
	default:
		cut = writeDefinitions(out, defs, format, res.sources, *noLimit)
	}
	if err := out.Flush(); err != nil {
		return fail("write: %v", err)
	}
	if grepBodyNotice {
		fmt.Fprintln(stderr, "zazat: --grep prints matching lines, not bodies; use PATH:LINE --body for whole bodies")
	}

	if total > len(defs) {
		notice := "zazat: showing %d of %d definitions (%d omitted); narrow with PATH, --kind or --name, raise with --limit N, or use --no-limit"
		if !fs.Changed("kind") && !fs.Changed("in") {
			notice += " (fields need -k field)"
		}
		fmt.Fprintf(stderr, notice+"\n", len(defs), total, total-len(defs))
	}
	if capped > 0 {
		fmt.Fprintf(stderr, "zazat: matching lines cut at %d per definition; %d definitions shown without all matching lines; use a narrower --grep, PATH:LINE --body for a whole definition, or --no-limit\n", defaultMatchLimit, capped)
	}
	switch {
	case cut == 0:
	case opts.grep != nil:
		fmt.Fprintf(stderr, "zazat: matching lines cut at %d lines; %d definitions shown without all matching lines; narrow with PATH, --kind, --name or --grep, or use --no-limit\n", defaultBodyLimit, cut)
	default:
		fmt.Fprintf(stderr, "zazat: bodies cut at %d lines; %d definitions shown without full body; narrow with PATH, --kind or --name, or use --no-limit\n", defaultBodyLimit, cut)
	}
	switch {
	case opts.in != "" && total == 0 && !res.inExists && len(res.inMembers) > 0:
		members := sortedUnique(res.inMembers)
		fmt.Fprintf(stderr, "zazat: --in takes an exact container type; %s is a member of %s; use --name '^%s$'\n", opts.in, joinMore(members), regexp.QuoteMeta(opts.in))
	case ambiguity != "":
		fmt.Fprintln(stderr, ambiguity)
	}
	if n := len(res.syntax); n > 0 {
		sort.Strings(res.syntax)
		noun := "files"
		if n == 1 {
			noun = "file"
		}
		fmt.Fprintf(stderr, "zazat: warning: syntax errors in %d %s; results may be incomplete: %s\n", n, noun, joinMore(res.syntax))
	}
	sort.Slice(res.notices, func(i, j int) bool {
		if res.notices[i].path != res.notices[j].path {
			return res.notices[i].path < res.notices[j].path
		}
		if res.notices[i].lines.Start != res.notices[j].lines.Start {
			return res.notices[i].lines.Start < res.notices[j].lines.Start
		}
		return res.notices[i].lines.End < res.notices[j].lines.End
	})
	for i, n := range res.notices {
		if i == 0 || n != res.notices[i-1] {
			location := fmt.Sprintf("%s:%d", n.path, n.lines.Start)
			if n.lines.End != n.lines.Start {
				location += fmt.Sprintf("-%d", n.lines.End)
			}
			fmt.Fprintf(stderr, "zazat: %s: no enclosing definition\n", location)
		}
	}
	sort.Slice(res.rangeErrors, func(i, j int) bool {
		if res.rangeErrors[i].path != res.rangeErrors[j].path {
			return res.rangeErrors[i].path < res.rangeErrors[j].path
		}
		return res.rangeErrors[i].line < res.rangeErrors[j].line
	})
	for _, e := range res.rangeErrors {
		fmt.Fprintf(stderr, "zazat: %s:%d: line out of range (file has %d lines)\n", e.path, e.line, e.count)
	}
	sort.Slice(res.errs, func(i, j int) bool { return displayError(cwd, res.errs[i]) < displayError(cwd, res.errs[j]) })
	for _, e := range res.errs {
		fmt.Fprintf(stderr, "zazat: %s\n", displayError(cwd, e))
	}

	switch {
	case len(res.errs) > 0 || len(res.rangeErrors) > 0:
		return 2
	case total == 0:
		return 1
	}
	return 0
}

func sortedUnique(items []string) []string {
	sorted := append([]string(nil), items...)
	sort.Strings(sorted)
	return slices.Compact(sorted)
}

func joinMore(items []string) string {
	const shown = 3
	if len(items) <= shown {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s (+%d more)", strings.Join(items[:shown], ", "), len(items)-shown)
}

func ambiguityNotice(defs []result, opts *options) string {
	if opts.name == nil || opts.in != "" || opts.qualified != nil {
		return ""
	}
	containers := map[string][]string{}
	for _, d := range defs {
		if d.Container != "" {
			containers[d.Name] = append(containers[d.Name], d.Container)
		}
	}
	var name string
	var found []string
	for n, c := range containers {
		if c = sortedUnique(c); len(c) >= 2 {
			if found != nil {
				return ""
			}
			name, found = n, c
		}
	}
	if found == nil {
		return ""
	}
	return fmt.Sprintf("zazat: %s is defined in %d containers: %s; add --in TYPE to pick one", name, len(found), joinMore(found))
}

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

func displayError(cwd string, err error) string {
	if pe, ok := errors.AsType[*os.PathError](err); ok {
		formatted := *pe
		formatted.Path = displayPath(cwd, pe.Path)
		return strings.Replace(err.Error(), pe.Error(), formatted.Error(), 1)
	}
	return err.Error()
}

func displayPath(cwd, abs string) string {
	rel, err := filepath.Rel(cwd, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}

func compile(flag, pattern string, ignoreCase bool) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, nil
	}
	if ignoreCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regexp for %s: %w", flag, err)
	}
	return re, nil
}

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

func selectEnclosing(defs []definition.Definition, ranges []definition.LineRange, path string, src []byte) ([]definition.Definition, []lineNotice, []lineRangeError) {
	selected := make([]bool, len(defs))
	count := bytes.Count(src, []byte("\n"))
	if len(src) > 0 && src[len(src)-1] != '\n' {
		count++
	}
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
				var matches []match
				if opts.grep != nil {
					matches = matchLines(opts.grep, src)
					// Line-selected files are still parsed to report bad ranges and unenclosed lines.
					if len(matches) == 0 && file.lines == nil {
						continue
					}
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
