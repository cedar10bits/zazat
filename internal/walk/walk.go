// Package walk resolves PATH arguments to the source files to analyze,
// honoring .gitignore.
package walk

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/gitignore"
)

// ArgError describes a PATH argument that cannot be processed. Arg is its
// cleaned absolute path. Input, set for an invalid line range, is the argument
// as typed.
type ArgError struct {
	Arg     string
	Missing bool
	Err     error
	Input   string
}

type root struct {
	abs   string
	isDir bool
	lines []definition.LineRange
}

func rootKey(r root) string {
	key := filepath.ToSlash(r.abs)
	suffix := ""
	if r.isDir && !strings.HasSuffix(key, "/") {
		suffix = "/"
	}
	if len(key) >= 2 && key[1] == ':' && key[0] >= 'a' && key[0] <= 'z' {
		return string(key[0]-'a'+'A') + key[1:] + suffix
	}
	return key + suffix
}

func compareRoots(a, b root) int {
	return strings.Compare(rootKey(a), rootKey(b))
}

var lineSuffix = regexp.MustCompile(`^:(\d+)(?:-(\d+))?(?::.*)?$`)

// Plan is a validated set of walk roots.
type Plan struct {
	roots    []root
	explicit map[string]bool
}

// Explicit reports whether abs is the cleaned absolute path of a file named in PATH.
func (p *Plan) Explicit(abs string) bool { return p.explicit[abs] }

// SingleFile reports whether the plan has exactly one file root.
func (p *Plan) SingleFile() bool { return len(p.roots) == 1 && !p.roots[0].isDir }

// Prepare validates every PATH (defaulting to ".") before any file is read.
// cwd must be an absolute path.
// supported reports whether a file has a handled extension; it applies to
// explicitly named files only, since traversal skips other files silently.
func Prepare(cwd string, args []string, supported func(path string) bool) (*Plan, []*ArgError) {
	if len(args) == 0 {
		args = []string{"."}
	}
	plan := Plan{explicit: make(map[string]bool)}
	var errs []*ArgError
	seen := map[string]int{}
	for _, arg := range args {
		r, argErr := parseArg(cwd, arg, supported)
		if argErr != nil {
			errs = append(errs, argErr)
			continue
		}
		abs, lines, infoDir := r.abs, r.lines, r.isDir

		if idx, ok := seen[abs]; ok {
			if plan.roots[idx].lines != nil {
				if lines == nil {
					plan.roots[idx].lines = nil
				} else {
					plan.roots[idx].lines = append(plan.roots[idx].lines, lines...)
				}
			}
			continue
		}
		if !infoDir {
			plan.explicit[abs] = true
		}
		seen[abs] = len(plan.roots)
		plan.roots = append(plan.roots, root{abs: abs, isDir: infoDir, lines: lines})
	}
	if len(errs) > 0 {
		return nil, errs
	}
	slices.SortFunc(plan.roots, compareRoots)
	return &plan, nil
}

// rawAbsolute avoids filepath.Join collapsing x/.. across a symlink.
// Windows root-relative (\x) and drive-relative (C:x) paths are not
// filepath.IsAbs; resolve them against cwd's volume rather than joining onto cwd.
func rawAbsolute(cwd, path string) string {
	switch {
	case filepath.IsAbs(path):
		return path
	case filepath.VolumeName(path) != "":
		if vol := filepath.VolumeName(path); strings.EqualFold(vol, filepath.VolumeName(cwd)) {
			return cwd + string(filepath.Separator) + path[len(vol):]
		}
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
		return path
	case path != "" && os.IsPathSeparator(path[0]):
		return filepath.VolumeName(cwd) + path
	}
	return cwd + string(filepath.Separator) + path
}

func parseArg(cwd, arg string, supported func(string) bool) (root, *ArgError) {
	raw := rawAbsolute(cwd, arg)
	_, rawErr := statArg(raw)
	abs := filepath.Clean(raw)
	var lines []definition.LineRange
	if rawErr != nil {
		for i := len(arg) - 1; i >= 0; i-- {
			if arg[i] != ':' {
				continue
			}
			m := lineSuffix.FindStringSubmatch(arg[i:])
			if m == nil {
				continue
			}
			candidate := rawAbsolute(cwd, arg[:i])
			st, e := statArg(candidate)
			if e != nil {
				continue
			}
			start, e1 := strconv.Atoi(m[1])
			end := start
			var e2 error
			if m[2] != "" {
				end, e2 = strconv.Atoi(m[2])
			}
			candidate = filepath.Clean(candidate)
			if e1 != nil || e2 != nil || start < 1 || end < start {
				return root{}, &ArgError{Arg: candidate, Input: arg, Err: errors.New("invalid line range")}
			}
			if st.IsDir() {
				return root{}, &ArgError{Arg: candidate, Err: errors.New("lines can only be specified for files")}
			}
			abs = candidate
			lines = []definition.LineRange{{Start: start, End: end}}
			break
		}
	}
	info, err := statArg(abs)
	if err != nil {
		return root{}, &ArgError{Arg: abs, Missing: errors.Is(err, fs.ErrNotExist), Err: unwrapPathError(err)}
	}
	if lines != nil && info.IsDir() {
		return root{}, &ArgError{Arg: abs, Err: errors.New("lines can only be specified for files")}
	}
	if !info.IsDir() && !supported(abs) {
		return root{}, &ArgError{Arg: abs, Err: errors.New("unsupported file type")}
	}
	return root{abs: abs, isDir: info.IsDir(), lines: lines}, nil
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
	hidden   bool
	noIgnore bool
}

// NewFilter validates globs and sets the traversal depth; -1 means unlimited.
func NewFilter(maxDepth int, globs []string, hidden, noIgnore bool) (Filter, error) {
	f := Filter{maxDepth: maxDepth, hidden: hidden, noIgnore: noIgnore}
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

// A single path.Match over the whole pattern can miss bad syntax after a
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
			if _, err := path.Match(pattern[start:i], ""); err != nil {
				return err
			}
			start = i + 1
		}
	}
	_, err := path.Match(pattern[start:], "")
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

// Walk calls emit on the caller goroutine once per supported file, at the first
// root that reaches it. Roots are ordered by absolute slash path, with a trailing
// slash for directories. Within each root, files are ordered by relative slash path.
// Directory walks and plain file roots emit nil lines. Line-only roots emit
// their merged ranges. Traversal continues past errors and returns them.
func (p *Plan) Walk(supported func(string) bool, filter Filter, emit func(string, []definition.LineRange)) []error {
	var errs []error
	emitted := map[string]bool{}
	send := func(path string) {
		if !emitted[path] {
			emitted[path] = true
			emit(path, nil)
		}
	}
	for _, r := range p.roots {
		if r.isDir {
			errs = append(errs, walkDir(r.abs, supported, filter, send)...)
		} else if !emitted[r.abs] && supported(r.abs) {
			emitted[r.abs] = true
			emit(r.abs, r.lines)
		}
	}
	return errs
}

// Directories must sort as name + "/" so walk order matches the byte order of paths.
func compareEntries(a, b fs.DirEntry) int {
	an, bn := a.Name(), b.Name()
	if len(an) < len(bn) && a.IsDir() && strings.HasPrefix(bn, an) {
		return int('/') - int(bn[len(an)])
	}
	if len(bn) < len(an) && b.IsDir() && strings.HasPrefix(an, bn) {
		return int(an[len(bn)]) - int('/')
	}
	return strings.Compare(an, bn)
}

func walkDir(start string, supported func(string) bool, filter Filter, send func(string)) []error {
	repo := ""
	if !filter.noIgnore {
		repo = repoRoot(start)
	}
	var inherited []gitignore.Pattern
	if repo != "" {
		rel, _ := filepath.Rel(repo, start)
		parts := splitRel(rel)
		for i := range parts {
			inherited = append(inherited, dirPatterns(filepath.Join(append([]string{repo}, parts[:i]...)...), parts[:i])...)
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
		if !filter.noIgnore {
			patterns = append(patterns[:len(patterns):len(patterns)], dirPatterns(dir, domain)...)
		}
		matcher := gitignore.NewMatcher(patterns)
		entries, err := os.ReadDir(dir)
		if err != nil {
			errs = append(errs, err)
			return
		}
		slices.SortFunc(entries, compareEntries)
		for _, e := range entries {
			name := e.Name()
			if name == ".git" || (!filter.hidden && strings.HasPrefix(name, ".")) || e.Type()&fs.ModeSymlink != 0 {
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

func dirPatterns(dir string, domain []string) []gitignore.Pattern {
	var patterns []gitignore.Pattern
	gitdir := filepath.Join(dir, ".git")
	if info, err := os.Stat(gitdir); err == nil {
		if !info.IsDir() {
			data, err := os.ReadFile(gitdir)
			if err != nil || !strings.HasPrefix(string(data), "gitdir: ") {
				gitdir = ""
			} else {
				gitdir = strings.TrimSpace(strings.TrimPrefix(string(data), "gitdir: "))
				if !filepath.IsAbs(gitdir) {
					gitdir = filepath.Join(dir, gitdir)
				}
			}
		}
		if gitdir != "" {
			if data, err := os.ReadFile(filepath.Join(gitdir, "commondir")); err == nil {
				common := strings.TrimSpace(string(data))
				if !filepath.IsAbs(common) {
					common = filepath.Join(gitdir, common)
				}
				gitdir = common
			}
			patterns = append(patterns, readPatterns(filepath.Join(gitdir, "info", "exclude"), domain)...)
		}
	}
	return append(patterns, readPatterns(filepath.Join(dir, ".gitignore"), domain)...)
}

func readPatterns(path string, domain []string) []gitignore.Pattern {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []gitignore.Pattern
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, gitignore.ParsePattern(normalizePattern(line), domain))
	}
	return out
}

// path.Match recognizes "[^" rather than Git's "[!" negation.
func normalizePattern(pattern string) string { return strings.ReplaceAll(pattern, "[!", "[^") }
