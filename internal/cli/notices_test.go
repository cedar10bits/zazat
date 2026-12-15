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

const (
	noDefinitionsNotice         = "zazat: no definitions found"
	noMatchingDefinitionsNotice = "zazat: no definitions with matching lines"
)

func TestNoticesZeroResults(t *testing.T) {
	grep := &options{grep: regexp.MustCompile("x")}
	for _, tc := range []struct {
		name string
		o    outcome
		res  scanResult
		want []string
	}{
		{"plain", outcome{opts: &options{}}, scanResult{}, []string{noDefinitionsNotice}},
		{"grep", outcome{opts: grep}, scanResult{}, []string{noMatchingDefinitionsNotice}},
		{"grep with body", outcome{opts: grep, grepBodyNotice: true}, scanResult{},
			[]string{"zazat: --grep prints matching lines, not bodies; use PATH:LINE --body for whole bodies", noMatchingDefinitionsNotice}},
		{"other notices", outcome{opts: &options{}}, scanResult{
			syntax:   []string{"a.go"},
			minified: []string{"b.js"},
			notices:  []lineNotice{{path: "a.go", lines: definition.LineRange{Start: 1, End: 1}}},
		}, []string{
			noDefinitionsNotice,
			"zazat: warning: syntax errors in 1 file; results may be incomplete: a.go",
			"zazat: skipped 1 minified file; use --include-minified to search them: b.js",
			"zazat: a.go:1: no enclosing definition",
		}},
		{"read error", outcome{opts: &options{}}, scanResult{errs: []error{errors.New("read failed")}},
			[]string{"zazat: read failed"}},
		{"range error", outcome{opts: grep}, scanResult{rangeErrors: []lineRangeError{{"a.go", 9, 2}}},
			[]string{"zazat: a.go:9: line out of range (file has 2 lines)"}},
		{"results", outcome{opts: &options{}, total: 1, shown: 1, next: 1}, scanResult{}, nil},
		{"skip past the only definition", outcome{opts: grep, total: 1, skip: 1}, scanResult{}, []string{"zazat: --skip 1 skips the only definition"}},
		{"skip past end", outcome{opts: grep, total: 3, skip: 3}, scanResult{}, []string{"zazat: --skip 3 skips all 3 definitions"}},
		{"skip past end with error", outcome{opts: grep, total: 3, skip: 5}, scanResult{errs: []error{errors.New("read failed")}}, []string{"zazat: read failed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := notices(tc.o, tc.res, "/"); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("notices = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNoticesFullOrderAndPurity(t *testing.T) {
	cwd := t.TempDir()
	first := &os.PathError{Op: "open", Path: filepath.Join(cwd, "z.go"), Err: errors.New("bad")}
	second := &os.PathError{Op: "open", Path: filepath.Join(cwd, "a.go"), Err: errors.New("bad")}
	n := lineNotice{path: "a.go", lines: definition.LineRange{Start: 3, End: 4}}
	res := scanResult{syntax: []string{"z.go", "a.go"}, minified: []string{"z.ts", "b.ts", "a.js", "c.js"}, notices: []lineNotice{{path: "z.go", lines: definition.LineRange{Start: 2, End: 2}}, n, n}, rangeErrors: []lineRangeError{{"z.go", 4, 1}, {"a.go", 9, 2}}, errs: []error{first, second}}
	o := outcome{grepBodyNotice: true, total: 3, budget: 16000, maxColumns: 1000, next: 1, shown: 1, incomplete: 1, capped: 1, clipped: 2, budgetCut: true, opts: &options{grep: regexp.MustCompile("x")}, ambiguity: "zazat: ambiguity", fieldsHint: true}
	got := notices(o, res, cwd)
	want := []string{"--grep prints", "output cut at 16000 bytes: definition 1 of 3 shown, 1 without all matching lines", "lines cut at 1000 bytes; 2 lines shown without full text", "ambiguity", "syntax errors in 2 files", "skipped 4 minified files; use --include-minified to search them: a.js, b.ts, c.js (+1 more)", "a.go:3-4: no enclosing", "z.go:2: no enclosing", "a.go:9: line out of range", "z.go:4: line out of range", "open a.go: bad", "open z.go: bad"}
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
	if lines := notices(o, res, cwd); !strings.Contains(lines[1], "1 without full body") {
		t.Fatal(lines[1])
	}
}

func TestCutNotice(t *testing.T) {
	plain, grep := &options{}, &options{grep: regexp.MustCompile("x")}
	stats := func(shown, incomplete, capped int, budgetCut bool) outputStats {
		return outputStats{shown: shown, incomplete: incomplete, capped: capped, budgetCut: budgetCut}
	}
	for _, tc := range []struct {
		name string
		o    outcome
		want string
	}{
		{"budget", outcome{opts: plain, total: 4812, next: 169, outputStats: stats(169, 0, 0, true), fieldsHint: true},
			"zazat: output cut at 16000 bytes: definitions 1-169 of 4812 shown; add --skip 169 to continue, narrow with PATH, --kind or --name, or use --no-limit (fields need -k field)"},
		{"body", outcome{opts: plain, total: 30, next: 6, outputStats: stats(12, 6, 0, true), fieldsHint: true},
			"zazat: output cut at 16000 bytes: definitions 1-12 of 30 shown, 6 without full body; add --skip 6 to continue, narrow with PATH, --kind or --name, or use --no-limit (fields need -k field)"},
		{"all shown, none omitted", outcome{opts: plain, total: 12, next: 6, outputStats: stats(12, 6, 0, true), fieldsHint: true},
			"zazat: output cut at 16000 bytes: definitions 1-12 of 12 shown, 6 without full body; add --skip 6 to continue, narrow with PATH, --kind or --name, or use --no-limit"},
		{"limit", outcome{opts: plain, total: 5, limit: 2, limitCut: true, next: 2, outputStats: stats(2, 0, 0, false)},
			"zazat: --limit 2: definitions 1-2 of 5 shown; add --skip 2 to continue, narrow with PATH, --kind or --name, raise --limit, or use --no-limit"},
		{"limit and budget", outcome{opts: plain, total: 500, limit: 300, limitCut: true, next: 169, outputStats: stats(169, 0, 0, true)},
			"zazat: --limit 300 and output cut at 16000 bytes: definitions 1-169 of 500 shown; add --skip 169 to continue, narrow with PATH, --kind or --name, raise --limit, or use --no-limit"},
		{"skipped single", outcome{opts: plain, total: 9, skip: 4, next: 5, outputStats: stats(1, 1, 0, true)},
			"zazat: output cut at 16000 bytes: definition 5 of 9 shown, 1 without full body; add --skip 5 to continue, narrow with PATH, --kind or --name, or use --no-limit"},
		{"last definition partial", outcome{opts: plain, total: 1, next: 1, outputStats: stats(1, 1, 0, true)},
			"zazat: output cut at 16000 bytes: definition 1 of 1 shown, 1 without full body; narrow with PATH, --kind or --name, or use --no-limit"},
		{"grep capped", outcome{opts: grep, total: 3, passed: 3, next: 3, outputStats: stats(3, 2, 2, true)},
			"zazat: output cut at 16000 bytes: definitions 1-3 of 3 shown, 2 without all matching lines; pass a heading's path:start-end as PATH for more lines of one definition, narrow with PATH, --kind, --name or --grep, or use --no-limit"},
		{"grep capped, path omitted", outcome{opts: grep, total: 3, passed: 3, next: 3, omitPath: true, outputStats: stats(3, 1, 1, true)},
			"zazat: output cut at 16000 bytes: definitions 1-3 of 3 shown, 1 without all matching lines; pass FILE:START-END from a heading as PATH for more lines of one definition, narrow with PATH, --kind, --name or --grep, or use --no-limit"},
		{"grep capped, json", outcome{opts: grep, total: 3, passed: 3, next: 3, json: true, outputStats: stats(3, 1, 1, true)},
			"zazat: output cut at 16000 bytes: definitions 1-3 of 3 shown, 1 without all matching lines; pass a row's path:start_line-end_line as PATH for more lines of one definition, narrow with PATH, --kind, --name or --grep, or use --no-limit"},
		{"grep capped, one passed", outcome{opts: grep, total: 3, passed: 1, next: 1, outputStats: stats(1, 1, 1, true)},
			"zazat: output cut at 16000 bytes: definition 1 of 3 shown, 1 without all matching lines; add --skip 1 to continue, narrow with PATH, --kind, --name or --grep, or use --no-limit"},
		{"grep capped, json, one skipped row", outcome{opts: grep, total: 4, skip: 1, passed: 3, next: 4, json: true, outputStats: stats(3, 1, 1, true)},
			"zazat: output cut at 16000 bytes: definitions 2-4 of 4 shown, 1 without all matching lines; pass a row's path:start_line-end_line as PATH for more lines of one definition, narrow with PATH, --kind, --name or --grep, or use --no-limit"},
		{"grep capped, path omitted, one passed", outcome{opts: grep, total: 3, passed: 1, next: 3, omitPath: true, outputStats: stats(1, 1, 1, true)},
			"zazat: output cut at 16000 bytes: definition 1 of 3 shown, 1 without all matching lines; narrow with PATH, --kind, --name or --grep, or use --no-limit"},
		{"grep cut", outcome{opts: grep, total: 40, passed: 30, next: 20, outputStats: stats(30, 12, 2, true)},
			"zazat: output cut at 16000 bytes: definitions 1-30 of 40 shown, 12 without all matching lines; add --skip 20 to continue, pass a heading's path:start-end as PATH for more lines of one definition, narrow with PATH, --kind, --name or --grep, or use --no-limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.o.budget = 16000
			if got := notices(tc.o, scanResult{}, "/"); len(got) != 1 || got[0] != tc.want {
				t.Errorf("got %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestNoticeMemberHintSuppressesAmbiguity(t *testing.T) {
	got := notices(outcome{opts: &options{in: "x"}, ambiguity: "zazat: ambiguity"}, scanResult{inMembers: []string{"B", "A", "A"}}, "/")
	if len(got) != 2 || got[0] != noDefinitionsNotice || !strings.Contains(got[1], "member of A, B") {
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
