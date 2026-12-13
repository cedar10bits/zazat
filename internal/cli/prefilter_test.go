package cli

import (
	"bytes"
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/walk"
)

func TestPrefilterLiterals(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		want    []literal
	}{
		{"^Parse", []literal{{"Parse", false}}},
		{"Parse|Format", []literal{{"Parse", false}, {"Format", false}}},
		{"abc|abd", []literal{{"ab", false}}},
		{"foo|.*", nil},
		{"(foo)?bar", []literal{{"bar", false}}},
		{"(foo)*", nil},
		{"(foo)+", []literal{{"foo", false}}},
		{"x{0,3}", nil},
		{"(abc){2}", []literal{{"abc", false}}},
		{"[Pp]arse", []literal{{"parse", true}}},
		{"(?i)parse", []literal{{"par", true}}},
		{"(?i)k", nil},
		{"(?i)é", nil},
		{"(?i)ſ", nil},
		{`Reader\.Read`, []literal{{"Reader", false}}},
		{"Getting started", []literal{{"Getting", false}}},
		{"Get started", []literal{{"started", false}}},
		{"(?i)one two", []literal{{"one", true}}},
		{`One\ two`, []literal{{"One", false}}},
		{`One\x20two`, []literal{{"One", false}}},
		{`\x{FFFD}abc`, []literal{{"abc", false}}},
		{"パース", []literal{{"パース", false}}},
		{"[^x]", nil},
		{"(foo|bar)baz", []literal{{"baz", false}}},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			p := newPrefilter(regexp.MustCompile(tc.pattern), nil, "")
			var got []literal
			if p != nil {
				got = p.clauses[0]
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPrefilterInClause(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want *prefilter
	}{
		{"Outer.Inner", &prefilter{clauses: [][]literal{{{text: "Inner"}}}}},
		{"Outer.", nil},
		{"Foo", &prefilter{clauses: [][]literal{{{text: "Foo"}}}}},
		{"Getting started", &prefilter{clauses: [][]literal{{{text: "Getting"}}}}},
		{"Get started", &prefilter{clauses: [][]literal{{{text: "started"}}}}},
		{"Outer.One two", &prefilter{clauses: [][]literal{{{text: "One"}}}}},
		{" ", nil},
	} {
		if got := newPrefilter(nil, nil, tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("prefilter for --in %q = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestPrefilterAdmits(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		source  string
		want    bool
	}{
		{"^Parse", "func Parse() {}", true},
		{"^Parse", "func PARSE() {}", false},
		{"Parse|Format", "func Format() {}", true},
		{"Parse|Format", "func Read() {}", false},
		{"[Pp]arse", "func PARSE() {}", true},
		{"[Pp]arse", "func Read() {}", false},
	} {
		p := newPrefilter(regexp.MustCompile(tc.pattern), nil, "")
		if p == nil {
			t.Fatalf("%q did not produce a prefilter", tc.pattern)
		}
		var lower []byte
		if got := p.admits([]byte(tc.source), &lower); got != tc.want {
			t.Errorf("prefilter for %q admits %q = %t, want %t", tc.pattern, tc.source, got, tc.want)
		}
	}
}

func TestPrefilterScan(t *testing.T) {
	root := project(t, map[string]string{
		"nested.py": "class Outer:\n    class Inner:\n        def run(self):\n            return 42\n",
		"hint.py":   "class Other:\n    def Foo(self): pass\n",
		"hint2.py":  "class Another:\n    def Foo(self): pass\n",
		"other.py":  "class Other:\n    def unrelated(self): pass\n",
		"names.go":  "\ufeffpackage p\r\nfunc Parſe() {}\r\nfunc FOO() {}\r\n",
		"upper.go":  "package p\nfunc PARSE() {}\n",
		"fold.go":   "package p\nfunc K() {}\nfunc ſ() {}\n",
		"setext.md": "One\ntwo\n===\n\n## Child\n",
	})
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"nested container", []string{"--in", "Outer.Inner", "--name", "^run$"}},
		{"qualified", []string{"-Q", `^Outer\.Inner\.run$`}},
		{"both regexes", []string{"--name", "^run$", "-Q", `Inner\.run$`}},
		{"no literal", []string{"--name", ".*"}},
		{"Unicode fold", []string{"--name", "^Parse$", "-i"}},
		{"ASCII fold", []string{"--name", "foo", "-i"}},
		{"mixed fold", []string{"upper.go", "--name", "[Pp]arse"}},
		{"Kelvin fold", []string{"fold.go", "--name", "^k$", "-i"}},
		{"long s fold", []string{"fold.go", "--name", "^s$", "-i"}},
		{"container hint", []string{"--in", "Foo", "--name", "bar"}},
		{"container exists", []string{"--in", "Outer.Inner", "--name", "absent"}},
		{"line notices", []string{"nested.py:3", "nested.py:80", "other.py:2", "other.py:80", "--name", "absent"}},
		{"body", []string{"--name", "Parſe", "--body"}},
		{"grep", []string{"--grep", "return", "--name", "run"}},
		{"setext name", []string{"--name", "One two"}},
		{"setext container", []string{"--in", "One two"}},
		{"setext qualified", []string{"-Q", `One two\.Child`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := parseConfig(tc.args)
			if err != nil {
				t.Fatal(err)
			}
			plan, errs := walk.Prepare(root, cfg.args, supported)
			if errs != nil {
				t.Fatal(errs)
			}
			type collectedScan struct {
				files []scannedFile
				meta  scanResult
			}
			collect := func() collectedScan {
				var collected collectedScan
				collected.meta = scan(plan, root, cfg.opts, cfg.filter, func(defs []result, src []byte) {
					collected.files = append(collected.files, scannedFile{defs, src})
				})
				meta := &collected.meta
				slices.Sort(meta.syntax)
				slices.Sort(meta.minified)
				slices.Sort(meta.inMembers)
				slices.SortFunc(meta.notices, func(a, b lineNotice) int {
					return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.lines.Start, b.lines.Start), cmp.Compare(a.lines.End, b.lines.End))
				})
				slices.SortFunc(meta.rangeErrors, func(a, b lineRangeError) int {
					return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.line, b.line), cmp.Compare(a.count, b.count))
				})
				slices.SortFunc(meta.errs, func(a, b error) int {
					return cmp.Compare(a.Error(), b.Error())
				})
				return collected
			}
			got := collect()
			cfg.opts.prefilter = nil
			want := collect()
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("filtered scan = %+v\nunfiltered scan = %+v", got, want)
			}
		})
	}
}

func TestPrefilterSyntaxWarning(t *testing.T) {
	root := project(t, map[string]string{
		"skipped.go": "package p\nfunc (\n",
		"parsed.go":  "package p\nfunc (\n// target\n",
	})
	stdout, stderr, code := run(t, root, "--name", "target")
	if stdout != "" || code != 1 || !strings.Contains(stderr, "syntax errors in 1 file") ||
		!strings.Contains(stderr, "parsed.go") || strings.Contains(stderr, "skipped.go") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestPrefilterNamesInFixtures(t *testing.T) {
	checkNamesInSource(t, "../golang/testdata", "../python/testdata", "../jsts/testdata", "../markdown/testdata")
}

func TestPrefilterNamesInCorpora(t *testing.T) {
	for _, env := range []string{"ZAZAT_TEST_GO_CORPUS", "ZAZAT_TEST_PYTHON_CORPUS", "ZAZAT_TEST_NODE_CORPUS"} {
		t.Run(env, func(t *testing.T) {
			root := os.Getenv(env)
			if root == "" {
				t.Skipf("set %s to a source directory", env)
			}
			checkNamesInSource(t, root)
		})
	}
}

func checkNamesInSource(t *testing.T, roots ...string) {
	t.Helper()
	extractors := map[*language]definition.Extractor{}
	definitions := 0
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			lang := languageFor(path)
			if !entry.Type().IsRegular() || lang == nil {
				return nil
			}
			ex := extractors[lang]
			if ex == nil {
				ex = lang.new()
				extractors[lang] = ex
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			defs, err := ex.Extract(path, src)
			if err != nil && !errors.Is(err, definition.ErrSyntax) {
				return err
			}
			definitions += len(defs)
			for _, d := range defs {
				for _, name := range []string{d.Name, d.Container} {
					for _, part := range strings.FieldsFunc(name, func(r rune) bool { return r == '.' || r == ' ' }) {
						if !bytes.Contains(src, []byte(part)) {
							t.Errorf("%s:%d: part %q of %q missing from source", path, d.StartLine, part, name)
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if definitions == 0 {
		t.Fatal("no definitions checked")
	}
}
