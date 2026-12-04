package walk

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestGlobRules(t *testing.T) {
	root := repo(t, map[string]string{".gitignore": "ignored.go\n", "a.go": "", "a_test.go": "", "ignored.go": "", "sub/b.go": "", "sub/c_test.go": ""})
	cases := []struct{ globs, args, want []string }{
		{[]string{"*.go"}, []string{"."}, []string{"a.go", "a_test.go", "sub/b.go", "sub/c_test.go"}},
		{[]string{"*.go", "!*_test.go", "a_test.go"}, []string{"."}, []string{"a.go", "a_test.go", "sub/b.go"}},
		{[]string{"!sub/"}, []string{"."}, []string{"a.go", "a_test.go"}},
		{[]string{"!*"}, []string{"a.go"}, []string{"a.go"}},
		{[]string{"ignored.go"}, []string{"."}, nil},
	}
	for _, tc := range cases {
		f, err := NewFilter(-1, tc.globs)
		if err != nil {
			t.Fatal(err)
		}
		p, errs := Prepare(root, tc.args, goOnly)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		var got []string
		p.Walk(goOnly, f, func(path string) {
			rel, _ := filepath.Rel(root, path)
			got = append(got, filepath.ToSlash(rel))
		})
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%v: got %v want %v", tc.globs, got, tc.want)
		}
	}
}

func TestGlobMatchesDirectoryName(t *testing.T) {
	root := repo(t, map[string]string{"cli/a.go": "", "cli/sub/b.go": "", "other/c.go": ""})
	p, errs := Prepare(root, []string{"."}, goOnly)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	filter, err := NewFilter(-1, []string{"cli"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	p.Walk(goOnly, filter, func(path string) {
		rel, _ := filepath.Rel(root, path)
		got = append(got, filepath.ToSlash(rel))
	})
	sort.Strings(got)
	if strings.Join(got, ",") != "cli/a.go,cli/sub/b.go" {
		t.Fatal(got)
	}
}
