package walk

import (
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

func TestGlobRules(t *testing.T) {
	root := repo(t, map[string]string{".gitignore": "ignored.go\n", "a.go": "", "a_test.go": "", "b[1].go": "", "ignored.go": "", "sub/b.go": "", "sub/c_test.go": ""})
	cases := []struct{ globs, args, want []string }{
		{[]string{"*.go"}, []string{"."}, []string{"a.go", "a_test.go", "b[1].go", "sub/b.go", "sub/c_test.go"}},
		{[]string{"*.go", "!*_test.go", "a_test.go"}, []string{"."}, []string{"a.go", "a_test.go", "b[1].go", "sub/b.go"}},
		{[]string{"!sub/"}, []string{"."}, []string{"a.go", "a_test.go", "b[1].go"}},
		{[]string{`b\[1].go`}, []string{"."}, []string{"b[1].go"}},
		{[]string{"!*"}, []string{"a.go"}, []string{"a.go"}},
		{[]string{"ignored.go"}, []string{"."}, nil},
	}
	for _, tc := range cases {
		f, err := NewFilter(-1, tc.globs, false, false)
		if err != nil {
			t.Fatal(err)
		}
		p, errs := Prepare(root, tc.args, goOnly)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		var got []string
		p.Walk(goOnly, f, func(path string, _ []definition.LineRange) {
			rel, _ := filepath.Rel(root, path)
			got = append(got, filepath.ToSlash(rel))
		})
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%v: got %v want %v", tc.globs, got, tc.want)
		}
	}
}

func TestGlobValidation(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		valid   bool
	}{
		{`file\*.go`, true}, {`[*].go`, true}, {`[abc]/*.go`, true}, {`[abc/*.go`, false}, {`abc\`, false},
	} {
		_, err := NewFilter(-1, []string{tc.pattern}, false, false)
		if (err == nil) != tc.valid {
			t.Errorf("pattern %q: error=%v", tc.pattern, err)
		}
	}
}

func TestLinePathsRootOrder(t *testing.T) {
	root := repo(t, map[string]string{"a.go": "", "nested/b.go": ""})
	if runtime.GOOS != "windows" {
		write(t, root, map[string]string{"a.go:foo": ""})
	}
	p, errs := Prepare(root, []string{"a.go:foo:7:column", "a.go:2", "nested"}, goOnly)
	if len(errs) != 1 || p != nil || errs[0].Missing != (runtime.GOOS == "windows") {
		t.Fatalf("invalid colon prefix: plan=%v, errors=%v", p, errs)
	}
	p, errs = Prepare(root, []string{"a.go:2", "nested"}, goOnly)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	f, _ := NewFilter(-1, nil, false, false)
	var got []string
	p.Walk(goOnly, f, func(path string, lines []definition.LineRange) {
		got = append(got, filepath.Base(path))
		if filepath.Base(path) == "a.go" && (len(lines) != 1 || lines[0].Start != 2) {
			t.Errorf("ranges %v", lines)
		}
	})
	if strings.Join(got, ",") != "a.go,b.go" {
		t.Errorf("root order %v", got)
	}
	_, errs = Prepare(root, []string{"missing.go", "missing.go"}, goOnly)
	if len(errs) != 2 || !errs[0].Missing || !errs[1].Missing {
		t.Errorf("missing errors %v", errs)
	}
}

func TestGlobMatchesDirectoryName(t *testing.T) {
	root := repo(t, map[string]string{"cli/a.go": "", "cli/sub/b.go": "", "other/c.go": ""})
	p, errs := Prepare(root, []string{"."}, goOnly)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	filter, err := NewFilter(-1, []string{"cli"}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	p.Walk(goOnly, filter, func(path string, _ []definition.LineRange) {
		rel, _ := filepath.Rel(root, path)
		got = append(got, filepath.ToSlash(rel))
	})
	sort.Strings(got)
	if strings.Join(got, ",") != "cli/a.go,cli/sub/b.go" {
		t.Fatal(got)
	}
}

func TestHiddenAndExclude(t *testing.T) {
	root := repo(t, map[string]string{".git/info/exclude": "skip.go\nkeep.go\n", ".git/secret.go": "", ".gitignore": "!keep.go\n.hidden/ignored.go\n", ".hidden/a.go": "", ".hidden/ignored.go": "", "skip.go": "", "keep.go": "", "plain.go": ""})
	for _, tc := range []struct {
		hidden bool
		want   string
	}{{false, "keep.go,plain.go"}, {true, ".hidden/a.go,keep.go,plain.go"}} {
		p, errs := Prepare(root, nil, goOnly)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		f, err := NewFilter(-1, nil, tc.hidden, false)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if errs := p.Walk(goOnly, f, func(path string, _ []definition.LineRange) {
			rel, _ := filepath.Rel(root, path)
			got = append(got, filepath.ToSlash(rel))
		}); len(errs) > 0 {
			t.Fatal(errs)
		}
		sort.Strings(got)
		if strings.Join(got, ",") != tc.want {
			t.Errorf("hidden=%v: %v", tc.hidden, got)
		}
	}
}

func TestNoIgnore(t *testing.T) {
	root := repo(t, map[string]string{
		".git/info/exclude": "excluded.go\n",
		".git/secret.go":    "",
		".gitignore":        "ignored.go\nsub/\n",
		".hidden.go":        "",
		"ignored.go":        "",
		"excluded.go":       "",
		"plain.go":          "",
		"sub/a.go":          "",
		"deep/ignored.go":   "",
		"pkg/.gitignore":    "nested.go\n",
		"pkg/nested.go":     "",
		"pkg/keep.go":       "",
	})
	walkWith := func(t *testing.T, start string, globs []string, hidden, noIgnore bool) string {
		t.Helper()
		p, errs := Prepare(root, []string{start}, goOnly)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		f, err := NewFilter(-1, globs, hidden, noIgnore)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if errs := p.Walk(goOnly, f, func(path string, _ []definition.LineRange) {
			rel, _ := filepath.Rel(root, path)
			got = append(got, filepath.ToSlash(rel))
		}); len(errs) > 0 {
			t.Fatal(errs)
		}
		sort.Strings(got)
		return strings.Join(got, ",")
	}
	for _, tc := range []struct {
		name     string
		start    string
		globs    []string
		hidden   bool
		noIgnore bool
		want     string
	}{
		{"default", ".", nil, false, false, "pkg/keep.go,plain.go"},
		{"no-ignore", ".", nil, false, true, "deep/ignored.go,excluded.go,ignored.go,pkg/keep.go,pkg/nested.go,plain.go,sub/a.go"},
		{"no-ignore with hidden", ".", nil, true, true, ".hidden.go,deep/ignored.go,excluded.go,ignored.go,pkg/keep.go,pkg/nested.go,plain.go,sub/a.go"},
		{"no-ignore with glob", ".", []string{"!sub"}, false, true, "deep/ignored.go,excluded.go,ignored.go,pkg/keep.go,pkg/nested.go,plain.go"},
		{"ancestor ignore applies", "deep", nil, false, false, ""},
		{"ancestor ignore disabled", "deep", nil, false, true, "deep/ignored.go"},
		{"ignored directory as PATH", "sub", nil, false, false, "sub/a.go"},
	} {
		if got := walkWith(t, tc.start, tc.globs, tc.hidden, tc.noIgnore); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
