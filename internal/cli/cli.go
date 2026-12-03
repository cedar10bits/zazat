// Package cli implements the zazat command line.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/spf13/pflag"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/golang"
	"github.com/cedar10bits/zazat/internal/jsts"
	"github.com/cedar10bits/zazat/internal/python"
	"github.com/cedar10bits/zazat/internal/walk"
)

const defaultLimit = 200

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
	in        string
	exported  bool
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
	return true
}

func helpText() string {
	return `zazat - list and search source definitions

Usage: zazat [PATH...] [OPTIONS]

PATH is a file or directory (default "."). Directories are walked
recursively and follow .gitignore. Output is one definition per line:
  path:start-end  [container] signature
Container is omitted if absent or known from --in or the signature.

Options:
  -k, --kind LIST        filter by kind, comma-separated: ` + definition.KindNames() + `
                         fields are hidden by default; use -k field
      --name REGEX       regexp matched against the name
  -Q, --qualified REGEX  regexp matched against the qualified name (Type.method)
      --in TYPE          exact container type, e.g. User or Outer.Inner; shows all kinds unless -k is set
      --long             include kind and qualified name with the signature
      --no-signature     show kind and qualified name without the signature
  -i, --ignore-case      make --name and -Q case-insensitive
      --exported         only exported definitions
      --lang LIST        filter by language, comma-separated: ` + languageNames() + `
      --limit N          maximum number of lines, 1 or more (default 200)
      --no-limit         remove the line limit
  -h, --help             show this help

Examples:
  zazat src/                           list definitions under src/
  zazat --in User -k method            methods of type User
  zazat -k function --name '^Parse' .  functions whose name starts with Parse
`
}

// Run executes zazat and returns its exit code. cwd must be an absolute path.
func Run(args []string, cwd string, stdout, stderr io.Writer) int {
	fs := pflag.NewFlagSet("zazat", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	kinds := fs.StringSliceP("kind", "k", nil, "filter by kind, comma-separated: "+definition.KindNames())
	name := fs.String("name", "", "regexp matched against the name")
	qualified := fs.StringP("qualified", "Q", "", "regexp matched against the qualified name (Type.method)")
	in := fs.String("in", "", "exact container type, e.g. User or Outer.Inner; shows all kinds unless -k is set")
	long := fs.Bool("long", false, "include kind and qualified name with the signature")
	noSignature := fs.Bool("no-signature", false, "show kind and qualified name without the signature")
	ignoreCase := fs.BoolP("ignore-case", "i", false, "make --name and -Q case-insensitive")
	exported := fs.Bool("exported", false, "only exported definitions")
	langs := fs.StringSlice("lang", nil, "filter by language, comma-separated: "+languageNames())
	limit := fs.Int("limit", defaultLimit, "maximum number of lines, 1 or more")
	noLimit := fs.Bool("no-limit", false, "remove the line limit")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			fmt.Fprint(stdout, helpText())
			return 0
		}
		fmt.Fprintf(stderr, "zazat: %v\n", err)
		return 2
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

	if fs.Changed("kind") && len(*kinds) == 0 {
		_, err := definition.ParseKind("")
		return fail("%v", err)
	}
	if fs.Changed("lang") && len(*langs) == 0 {
		_, err := parseLanguage("")
		return fail("%v", err)
	}
	opts := &options{in: *in, exported: *exported}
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
	var err error
	if opts.name, err = compile("--name", *name, *ignoreCase); err != nil {
		return fail("%v", err)
	}
	if opts.qualified, err = compile("--qualified", *qualified, *ignoreCase); err != nil {
		return fail("%v", err)
	}

	plan, argErrs := walk.Prepare(cwd, fs.Args(), supported)
	if argErrs != nil {
		missing := false
		for _, e := range argErrs {
			fmt.Fprintf(stderr, "zazat: %s: %v\n", displayPath(cwd, e.Arg), e.Err)
			missing = missing || e.Missing
		}
		if missing {
			fmt.Fprintln(stderr, "zazat: to search by name, use --name REGEX")
		}
		return 2
	}

	res := scan(plan, cwd, opts)
	defs := res.defs
	sort.SliceStable(defs, func(i, j int) bool {
		if defs[i].Path != defs[j].Path {
			return defs[i].Path < defs[j].Path
		}
		return defs[i].StartLine < defs[j].StartLine
	})

	total := len(defs)
	if !*noLimit && total > *limit {
		defs = defs[:*limit]
	}
	out := bufio.NewWriter(stdout)
	for _, d := range defs {
		fmt.Fprintln(out, formatLine(d, lineFormat{long: *long, noSignature: *noSignature, containerKnown: opts.in != ""}))
	}
	if err := out.Flush(); err != nil {
		return fail("write: %v", err)
	}

	if total > len(defs) {
		notice := "zazat: showing %d of %d definitions (%d omitted); narrow with PATH, --kind or --name"
		if !fs.Changed("kind") && !fs.Changed("in") {
			notice += " (fields need -k field)"
		}
		fmt.Fprintf(stderr, notice+"\n", len(defs), total, total-len(defs))
	}
	if n := len(res.syntax); n > 0 {
		sort.Strings(res.syntax)
		shown := res.syntax
		more := ""
		if n > 3 {
			shown = shown[:3]
			more = fmt.Sprintf(" (+%d more)", n-3)
		}
		noun := "files"
		if n == 1 {
			noun = "file"
		}
		fmt.Fprintf(stderr, "zazat: warning: syntax errors in %d %s; results may be incomplete: %s%s\n", n, noun, strings.Join(shown, ", "), more)
	}
	for _, e := range res.errs {
		fmt.Fprintf(stderr, "zazat: %s\n", displayError(cwd, e))
	}

	switch {
	case len(res.errs) > 0:
		return 2
	case total == 0:
		return 1
	}
	return 0
}

type lineFormat struct {
	long, noSignature, containerKnown bool
}

func formatLine(d definition.Definition, format lineFormat) string {
	location := fmt.Sprintf("%s:%d-%d", d.Path, d.StartLine, d.EndLine)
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

type scanResult struct {
	defs   []definition.Definition
	syntax []string
	errs   []error
}

// scan parses every file of the plan on one extractor set per worker and
// returns the definitions that pass the filters, in no particular order.
func scan(plan *walk.Plan, cwd string, opts *options) scanResult {
	paths := make(chan string, 64)
	var walkErrs []error
	go func() {
		walkErrs = plan.Walk(opts.selected, func(p string) { paths <- p })
		close(paths)
	}()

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
			for abs := range paths {
				lang := languageFor(abs)
				ex, ok := extractors[lang]
				if !ok {
					var err error
					if ex, err = lang.new(); err != nil {
						res.errs = append(res.errs, fmt.Errorf("init %s extractor: %w", filepath.Ext(abs), err))
						extractors[lang] = nil
						continue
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
				defs, err := ex.Extract(path, src)
				switch {
				case errors.Is(err, definition.ErrSyntax):
					res.syntax = append(res.syntax, path)
				case err != nil:
					res.errs = append(res.errs, fmt.Errorf("%s: %w", path, err))
					continue
				}
				for _, d := range defs {
					if opts.match(d) {
						res.defs = append(res.defs, d)
					}
				}
			}
		}(&results[w])
	}
	wg.Wait()

	var all scanResult
	for _, r := range results {
		all.defs = append(all.defs, r.defs...)
		all.syntax = append(all.syntax, r.syntax...)
		all.errs = append(all.errs, r.errs...)
	}
	all.errs = append(all.errs, walkErrs...)
	return all
}
