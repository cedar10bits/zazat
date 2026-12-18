package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/pflag"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/walk"
)

type options struct {
	langs           map[string]bool
	kinds           map[definition.Kind]bool
	name            *regexp.Regexp
	qualified       *regexp.Regexp
	prefilter       *prefilter
	sig             *regexp.Regexp
	grep            *regexp.Regexp
	in              string
	exported        bool
	unexported      bool
	body            bool
	includeMinified bool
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
	if o.exported && !d.Exported || o.unexported && d.Exported {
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

type config struct {
	args                                                []string
	opts                                                *options
	filter                                              walk.Filter
	format                                              lineFormat
	limit, skip, budget, maxColumns                     int
	jsonOutput, grepBodyNotice, fieldsHint, showVersion bool
}

func parseConfig(args []string) (config, error) {
	fs := pflag.NewFlagSet("zazat", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	kinds := fs.StringSliceP("kind", "k", nil, "filter by kind, comma-separated: "+definition.KindNames())
	sig := fs.String("sig", "", "signature regexp")
	globs := fs.StringArrayP("glob", "g", nil, "path glob")
	showVersion := fs.Bool("version", false, "show the version")
	hidden := fs.Bool("hidden", false, "walk hidden entries")
	noIgnore := fs.Bool("no-ignore", false, "do not apply .gitignore or .git/info/exclude")
	includeMinified := fs.Bool("include-minified", false, "also parse minified JavaScript and TypeScript")
	maxDepth := fs.Int("max-depth", -1, "maximum depth")
	jsonOutput := fs.Bool("json", false, "JSON Lines")
	grep := fs.String("grep", "", "regexp matched against source lines")
	name := fs.String("name", "", "regexp matched against the name")
	qualified := fs.StringP("qualified", "Q", "", "regexp matched against the qualified name (Type.method)")
	in := fs.String("in", "", "exact container type, e.g. User or Outer.Inner; shows all kinds unless -k is set")
	noSignature := fs.Bool("no-signature", false, "show kind and qualified name without the signature")
	ignoreCase := fs.BoolP("ignore-case", "i", false, "make --name, -Q, --sig and --grep case-insensitive")
	fixed := fs.BoolP("fixed-strings", "F", false, "treat --name, -Q, --sig and --grep patterns as literal strings")
	word := fs.BoolP("word-regexp", "w", false, "match --name, -Q, --sig and --grep patterns only at word boundaries")
	exported := fs.Bool("exported", false, "only exported definitions")
	unexported := fs.Bool("unexported", false, "only definitions that are not exported")
	langs := fs.StringSlice("lang", nil, "filter by language, comma-separated: "+languageNames())
	doc := fs.Bool("doc", false, "start ranges at the leading doc comment and print docstrings in full")
	body := fs.Bool("body", false, "print each definition's source below its line")
	numberedBody := fs.Bool("numbered-body", false, "print each definition's source with line numbers (implies --body)")
	limit := fs.Int("limit", 0, "maximum number of definitions, 1 or more")
	skip := fs.Int("skip", 0, "skip the first N definitions")
	noLimit := fs.Bool("no-limit", false, "remove the output budget and the per-definition cap")
	maxColumns := fs.Int("max-columns", defaultMaxColumns, "cut body and matching lines to N bytes when that shortens them")

	for _, name := range []string{"name", "sig", "qualified", "in", "grep"} {
		flag := fs.Lookup(name)
		flag.Value = &singleValue{Value: flag.Value, name: name}
	}

	if err := rejectFlagValues(fs, args); err != nil {
		return config{}, err
	}
	if err := fs.Parse(args); err != nil {
		if repeated, ok := errors.AsType[repeatedFilter](err); ok {
			return config{}, repeated
		}
		if hint := unknownFlagHint(fs, err); hint != "" {
			return config{}, fmt.Errorf("%w\nzazat: did you mean --%s?", err, hint)
		}
		return config{}, err
	}
	if *showVersion {
		return config{showVersion: true}, nil
	}

	if slices.Contains(fs.Args(), "") {
		return config{}, fmt.Errorf("PATH must not be empty")
	}

	if fs.Changed("limit") {
		if *noLimit {
			return config{}, fmt.Errorf("--limit and --no-limit cannot be used together")
		}
		switch {
		case *limit == 0:
			return config{}, fmt.Errorf("--limit must be 1 or more; use --no-limit to remove the limit")
		case *limit < 0:
			return config{}, fmt.Errorf("--limit must be 1 or more")
		}
	}

	if *exported && *unexported {
		return config{}, fmt.Errorf("--exported and --unexported cannot be used together")
	}
	if *skip < 0 {
		return config{}, fmt.Errorf("--skip must be 0 or more")
	}
	if *maxColumns < 0 {
		return config{}, fmt.Errorf("--max-columns must be 0 or more")
	}

	if fs.Changed("max-depth") && *maxDepth < 0 {
		return config{}, fmt.Errorf("--max-depth must be non-negative")
	}
	filter, err := walk.NewFilter(*maxDepth, *globs, *hidden, *noIgnore)
	if err != nil {
		return config{}, fmt.Errorf("%v", err)
	}
	if fs.Changed("kind") && len(*kinds) == 0 {
		_, err := definition.ParseKind("")
		return config{}, fmt.Errorf("%v", err)
	}
	if fs.Changed("lang") && len(*langs) == 0 {
		_, err := parseLanguage("")
		return config{}, fmt.Errorf("%v", err)
	}
	opts := &options{in: *in, exported: *exported, unexported: *unexported, body: *body || *numberedBody, includeMinified: *includeMinified}
	grepBodyNotice := false
	if fs.Changed("grep") {
		if *grep == "" {
			return config{}, fmt.Errorf("--grep requires a non-empty regexp")
		}
		grepBodyNotice = opts.body
		opts.body = false
	}
	if len(*kinds) > 0 {
		opts.kinds = map[definition.Kind]bool{}
		for _, s := range *kinds {
			k, err := definition.ParseKind(s)
			if err != nil {
				return config{}, fmt.Errorf("%v", err)
			}
			opts.kinds[k] = true
		}
	}
	if len(*langs) > 0 {
		opts.langs = map[string]bool{}
		for _, s := range *langs {
			l, err := parseLanguage(s)
			if err != nil {
				return config{}, fmt.Errorf("%v", err)
			}
			opts.langs[l] = true
		}
	}
	mode := matchMode{ignoreCase: *ignoreCase, fixed: *fixed, word: *word}
	if opts.sig, err = compile("--sig", *sig, mode); err != nil {
		return config{}, fmt.Errorf("%v", err)
	}
	if opts.name, err = compile("--name", *name, mode); err != nil {
		return config{}, fmt.Errorf("%v", err)
	}
	if opts.qualified, err = compile("--qualified", *qualified, mode); err != nil {
		return config{}, fmt.Errorf("%v", err)
	}

	opts.prefilter = newPrefilter(opts.name, opts.qualified, opts.in)

	if opts.grep, err = compile("--grep", *grep, mode); err != nil {
		return config{}, fmt.Errorf("%v", err)
	}
	budget := outputBudget
	if *noLimit || *jsonOutput {
		budget = 0
	}

	return config{args: fs.Args(), opts: opts, filter: filter, format: lineFormat{noSignature: *noSignature, containerKnown: opts.in != "", doc: *doc, numberedBody: *numberedBody}, limit: *limit, skip: *skip, budget: budget, maxColumns: *maxColumns, jsonOutput: *jsonOutput, grepBodyNotice: grepBodyNotice, fieldsHint: !fs.Changed("kind") && !fs.Changed("in")}, nil
}

type repeatedFilter string

func (f repeatedFilter) Error() string { return "--" + string(f) + " cannot be repeated" }

type singleValue struct {
	pflag.Value
	name string
	set  bool
}

func (v *singleValue) Set(value string) error {
	if v.set {
		return repeatedFilter(v.name)
	}
	v.set = true
	return v.Value.Set(value)
}

func unknownFlagHint(fs *pflag.FlagSet, err error) string {
	name, ok := strings.CutPrefix(err.Error(), "unknown flag: --")
	if !ok {
		return ""
	}
	if name == "include" {
		return "glob"
	}
	best, bestDistance := "", 3
	prefix, prefixCount := "", 0
	consider := func(candidate string) {
		if strings.HasPrefix(candidate, name) {
			prefix, prefixCount = candidate, prefixCount+1
		}
		distance := editDistance(name, candidate)
		if distance < bestDistance && distance < len(name) {
			best, bestDistance = candidate, distance
		}
	}
	fs.VisitAll(func(flag *pflag.Flag) { consider(flag.Name) })
	consider("help")
	if prefixCount == 1 {
		return prefix
	}
	return best
}

func editDistance(a, b string) int {
	previous := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := range len(a) {
		current := make([]int, len(b)+1)
		current[0] = i + 1
		for j := range len(b) {
			cost := 0
			if a[i] != b[j] {
				cost = 1
			}
			current[j+1] = min(current[j]+1, previous[j+1]+1, previous[j]+cost)
		}
		previous = current
	}
	return previous[len(b)]
}

func rejectFlagValues(fs *pflag.FlagSet, args []string) error {
	known := map[string]bool{"-h": true, "--help": true}
	fs.VisitAll(func(f *pflag.Flag) {
		known["--"+f.Name] = true
		if f.Shorthand != "" {
			known["-"+f.Shorthand] = true
		}
	})
	valued := map[string]bool{"--name": true, "-Q": true, "--qualified": true, "--sig": true, "--grep": true, "--in": true, "-g": true, "--glob": true}
	for i := 0; i+1 < len(args) && args[i] != "--"; i++ {
		if valued[args[i]] && known[args[i+1]] {
			return fmt.Errorf("%s value %q is a zazat flag; write %s=%s to use it as the value", args[i], args[i+1], args[i], args[i+1])
		}
	}
	return nil
}

type matchMode struct{ ignoreCase, fixed, word bool }

func compile(flag, pattern string, mode matchMode) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, nil
	}
	if mode.fixed {
		pattern = regexp.QuoteMeta(pattern)
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return nil, fmt.Errorf("invalid regexp for %s: %w", flag, err)
	}
	if mode.word {
		pattern = `\b(?:` + pattern + `)\b`
	}
	if mode.ignoreCase {
		pattern = "(?i)" + pattern
	}
	return regexp.MustCompile(pattern), nil
}
