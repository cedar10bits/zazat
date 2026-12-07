package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/walk"
)

func TestNoticesFullOrderAndPurity(t *testing.T) {
	cwd := t.TempDir()
	first := &os.PathError{Op: "open", Path: filepath.Join(cwd, "z.go"), Err: errors.New("bad")}
	second := &os.PathError{Op: "open", Path: filepath.Join(cwd, "a.go"), Err: errors.New("bad")}
	n := lineNotice{path: "a.go", lines: definition.LineRange{Start: 3, End: 4}}
	res := scanResult{syntax: []string{"z.go", "a.go"}, minified: []string{"z.ts", "b.ts", "a.js", "c.js"}, notices: []lineNotice{{path: "z.go", lines: definition.LineRange{Start: 2, End: 2}}, n, n}, rangeErrors: []lineRangeError{{"z.go", 4, 1}, {"a.go", 9, 2}}, errs: []error{first, second}}
	o := outcome{grepBodyNotice: true, total: 3, shown: 1, capped: 2, cut: 1, opts: &options{grep: regexp.MustCompile("x")}, ambiguity: "zazat: ambiguity", fieldsHint: true}
	got := notices(o, res, cwd)
	want := []string{"--grep prints", "showing 1 of 3", "matching lines cut at 10 per definition", "matching lines cut at 1000 lines", "ambiguity", "syntax errors in 2 files", "skipped 4 minified files; use --include-minified to search them: a.js, b.ts, c.js (+1 more)", "a.go:3-4: no enclosing", "z.go:2: no enclosing", "a.go:9: line out of range", "z.go:4: line out of range", "open a.go: bad", "open z.go: bad"}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for i := range want {
		if !strings.Contains(got[i], want[i]) {
			t.Errorf("%d got %q want %q", i, got[i], want[i])
		}
	}
	if res.syntax[0] != "z.go" || res.minified[0] != "z.ts" || res.notices[0].path != "z.go" || res.errs[0] != first {
		t.Fatal("notices mutated input")
	}
	for _, hint := range []bool{false, true} {
		o.fieldsHint = hint
		lines := notices(o, res, cwd)
		if strings.Contains(lines[1], "fields need -k field") != hint {
			t.Fatal(lines[1])
		}
	}
	o.opts = &options{}
	if lines := notices(o, res, cwd); !strings.Contains(lines[3], "bodies cut at 1000 lines") {
		t.Fatal(lines[3])
	}
}

func TestNoticeMemberHintSuppressesAmbiguity(t *testing.T) {
	got := notices(outcome{opts: &options{in: "x"}, ambiguity: "zazat: ambiguity"}, scanResult{inMembers: []string{"B", "A", "A"}}, "/")
	if len(got) != 1 || !strings.Contains(got[0], "member of A, B") {
		t.Fatal(got)
	}
}

func TestArgErrorLinesHint(t *testing.T) {
	cwd := t.TempDir()
	err := errors.New("bad")
	for _, missing := range []bool{false, true} {
		got := argErrorLines(cwd, []*walk.ArgError{{Arg: filepath.Join(cwd, "x"), Err: err, Missing: missing}})
		want := []string{"zazat: x: bad"}
		if missing {
			want = append(want, "zazat: to search by name, use --name REGEX")
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatal(got, want)
		}
	}
}
