// Package walk resolves PATH arguments to the source files to analyze,
// honoring .gitignore.
package walk

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

// ArgError describes a PATH argument that cannot be processed. Arg is its
// cleaned absolute path.
type ArgError struct {
	Arg     string
	Missing bool
	Err     error
}

type root struct {
	abs   string
	isDir bool
}

// Plan is a validated set of walk roots.
type Plan struct {
	roots []root
}

// Prepare validates every PATH (defaulting to ".") before any file is read.
// cwd must be an absolute path.
// supported reports whether a file has a handled extension; it applies to
// explicitly named files only, since traversal skips other files silently.
func Prepare(cwd string, args []string, supported func(path string) bool) (*Plan, []*ArgError) {
	if len(args) == 0 {
		args = []string{"."}
	}
	var plan Plan
	var errs []*ArgError
	seen := map[string]bool{}
	for _, arg := range args {
		abs := arg
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(cwd, abs)
		}
		abs = filepath.Clean(abs)
		info, err := os.Stat(abs)
		if err != nil {
			errs = append(errs, &ArgError{Arg: abs, Missing: errors.Is(err, fs.ErrNotExist), Err: unwrapPathError(err)})
			continue
		}
		if !info.IsDir() && !supported(abs) {
			errs = append(errs, &ArgError{Arg: abs, Err: errors.New("unsupported file type")})
			continue
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		plan.roots = append(plan.roots, root{abs: abs, isDir: info.IsDir()})
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return &plan, nil
}

func unwrapPathError(err error) error {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err
	}
	return err
}

// Filter controls traversal; its zero value visits no directory children.
type Filter struct {
	maxDepth int
	patterns []gitignore.Pattern
	positive bool
}

// NewFilter validates globs and sets the traversal depth; -1 means unlimited.
func NewFilter(maxDepth int, globs []string) (Filter, error) {
	f := Filter{maxDepth: maxDepth}
	for _, glob := range globs {
		pattern := strings.TrimPrefix(glob, "!")
		if strings.Trim(pattern, "/") == "" || strings.ContainsAny(pattern, "{}") {
			return f, fmt.Errorf("invalid glob %q", glob)
		}
		pattern = normalizePattern(pattern)
		if err := validateGlob(pattern); err != nil {
			return f, fmt.Errorf("invalid glob %q: %w", glob, err)
		}
		if !strings.HasPrefix(glob, "!") {
			f.positive = true
		}
		f.patterns = append(f.patterns, gitignore.ParsePattern(normalizePattern(glob), nil))
	}
	return f, nil
}

// A single filepath.Match over the whole pattern can miss bad syntax after a
// '*', so each chunk is checked separately.
func validateGlob(pattern string) error {
	start := 0
	inClass := false
	escaped := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		switch c {
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '*', '/':
			if c == '*' && inClass {
				continue
			}
			if _, err := filepath.Match(pattern[start:i], ""); err != nil {
				return err
			}
			start = i + 1
		}
	}
	_, err := filepath.Match(pattern[start:], "")
	return err
}

func (f Filter) accepts(parts []string, dir bool) bool {
	included := !f.positive || dir
	for _, p := range f.patterns {
		switch p.Match(parts, dir) {
		case gitignore.Exclude:
			included = true
		case gitignore.Include:
			included = false
		}
	}
	return included
}

// Walk calls emit once per distinct file that supported accepts, explicitly
// named files included, in discovery order. Errors met while traversing are
// returned after the walk completes; traversal continues past them.
func (p *Plan) Walk(supported func(path string) bool, filter Filter, emit func(path string)) []error {
	var errs []error
	emitted := map[string]bool{}
	send := func(path string) {
		if !emitted[path] {
			emitted[path] = true
			emit(path)
		}
	}
	for _, r := range p.roots {
		if !r.isDir && supported(r.abs) {
			send(r.abs)
		}
	}
	for _, r := range p.roots {
		if r.isDir {
			errs = append(errs, walkDir(r.abs, supported, filter, send)...)
		}
	}
	return errs
}

func walkDir(start string, supported func(string) bool, filter Filter, send func(string)) []error {
	repo := repoRoot(start)
	var inherited []gitignore.Pattern
	if repo != "" {
		rel, _ := filepath.Rel(repo, start)
		parts := splitRel(rel)
		for i := range parts {
			inherited = append(inherited, readPatterns(filepath.Join(append([]string{repo}, parts[:i]...)...), parts[:i])...)
		}
		if len(parts) > 0 && gitignore.NewMatcher(inherited).Match(parts, true) {
			inherited = nil
		}
	}
	base := start
	if repo != "" {
		base = repo
	}
	var errs []error
	var visit func(dir string, patterns []gitignore.Pattern, depth int)
	visit = func(dir string, patterns []gitignore.Pattern, depth int) {
		if filter.maxDepth >= 0 && depth >= filter.maxDepth {
			return
		}
		rel, _ := filepath.Rel(base, dir)
		domain := splitRel(rel)
		patterns = append(patterns[:len(patterns):len(patterns)], readPatterns(dir, domain)...)
		matcher := gitignore.NewMatcher(patterns)
		entries, err := os.ReadDir(dir)
		if err != nil {
			errs = append(errs, err)
			return
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || e.Type()&fs.ModeSymlink != 0 {
				continue
			}
			full := filepath.Join(dir, name)
			if matcher.Match(append(append([]string{}, domain...), name), e.IsDir()) {
				continue
			}
			relPath, _ := filepath.Rel(start, full)
			if !filter.accepts(splitRel(relPath), e.IsDir()) {
				continue
			}
			if e.IsDir() {
				visit(full, patterns, depth+1)
			} else if supported(full) {
				send(full)
			}
		}
	}
	visit(start, inherited, 0)
	return errs
}

func repoRoot(start string) string {
	for d := start; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

func splitRel(rel string) []string {
	if rel == "." || rel == "" {
		return nil
	}
	return strings.Split(filepath.ToSlash(rel), "/")
}

// readPatterns parses dir/.gitignore. go-git's ParsePattern treats only "[^"
// as bracket negation (it delegates to filepath.Match), so "[!" is rewritten.
func readPatterns(dir string, domain []string) []gitignore.Pattern {
	f, err := os.Open(filepath.Join(dir, ".gitignore"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []gitignore.Pattern
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, gitignore.ParsePattern(normalizePattern(line), domain))
	}
	return out
}

func normalizePattern(pattern string) string { return strings.ReplaceAll(pattern, "[!", "[^") }
