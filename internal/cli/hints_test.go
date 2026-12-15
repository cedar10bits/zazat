package cli

import (
	"strings"
	"testing"
)

const hintsGo = `package p

type A struct{}
type B struct{}
type C struct{}
type D struct{}
type E struct{}
type Lonely struct{ Close int }

func (A) Close() {}
func (B) Close() {}
func (C) Close() {}
func (D) Close() {}
func (E) Close() {}
func (A) Open()  {}
func (B) Open()  {}
func (A) Only()  {}
func Free()      {}
func (A) Free2() {}
`

func TestInHint(t *testing.T) {
	const openHint = "\nzazat: --in takes an exact container type; Open is a member of A, B; use --name '^Open$'\n"
	root := project(t, map[string]string{"a.go": hintsGo})
	for _, tc := range []struct {
		name   string
		args   []string
		stderr string
		code   int
	}{
		{"few members", []string{"--in", "Open"}, noDefinitionsNotice + openHint, 1},
		{"capped members", []string{"--in", "Close"}, noDefinitionsNotice + "\nzazat: --in takes an exact container type; Close is a member of A, B, C (+3 more); use --name '^Close$'\n", 1},
		{"single member", []string{"--in", "Only"}, noDefinitionsNotice + "\nzazat: --in takes an exact container type; Only is a member of A; use --name '^Only$'\n", 1},
		{"with grep", []string{"--in", "Open", "--grep", "Open"}, noMatchingDefinitionsNotice + openHint, 1},
		{"json", []string{"--in", "Open", "--json"}, noDefinitionsNotice + openHint, 1},
		{"existing type", []string{"--in", "Lonely", "-k", "method"}, noDefinitionsNotice + "\n", 1},
		{"unknown", []string{"--in", "Nothing"}, noDefinitionsNotice + "\n", 1},
		{"top-level function", []string{"--in", "Free"}, noDefinitionsNotice + "\n", 1},
		{"members found", []string{"--in", "A", "-k", "method", "--name", "^Open$"}, "", 0},
		{"filtered out by kind", []string{"--in", "Lonely", "-k", "function"}, noDefinitionsNotice + "\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := run(t, root, tc.args...)
			if code != tc.code || stderr != tc.stderr || (tc.code == 1 && out != "") {
				t.Errorf("code=%d stderr=%q stdout=%q", code, stderr, out)
			}
		})
	}
}

func TestInHintQuotesRegexpMetacharacters(t *testing.T) {
	root := project(t, map[string]string{"a.py": "class C:\n    def a_b(self): pass\n"})
	_, stderr, _ := run(t, root, "--in", "a_b")
	if want := "use --name '^a_b$'\n"; !strings.HasSuffix(stderr, want) {
		t.Errorf("stderr=%q", stderr)
	}
	root = project(t, map[string]string{"a.ts": "class C {\n  $x() {}\n}\n"})
	_, stderr, _ = run(t, root, "--in", "$x")
	if want := `use --name '^\$x$'` + "\n"; !strings.HasSuffix(stderr, want) {
		t.Errorf("stderr=%q", stderr)
	}
}

func TestAmbiguityNotice(t *testing.T) {
	root := project(t, map[string]string{"a.go": hintsGo})
	closeNotice := "zazat: Close is defined in 6 containers: A, B, C (+3 more); add --in TYPE to pick one\n"
	for _, tc := range []struct {
		name   string
		args   []string
		stderr string
	}{
		{"ambiguous", []string{"--name", "^Open$"}, "zazat: Open is defined in 2 containers: A, B; add --in TYPE to pick one\n"},
		{"capped list", []string{"--name", "^Close$", "-k", "method"}, "zazat: Close is defined in 5 containers: A, B, C (+2 more); add --in TYPE to pick one\n"},
		{"field joins methods", []string{"--name", "^Close$", "-k", "method,field"}, closeNotice},
		{"json", []string{"--name", "^Open$", "--json"}, "zazat: Open is defined in 2 containers: A, B; add --in TYPE to pick one\n"},
		{"grep", []string{"--name", "^Open$", "--grep", "Open"}, "zazat: Open is defined in 2 containers: A, B; add --in TYPE to pick one\n"},
		{"limit does not hide it", []string{"--name", "^Open$", "--limit", "1"}, ""},
		{"in", []string{"--name", "^Open$", "--in", "A"}, ""},
		{"qualified", []string{"--name", "^Open$", "-Q", "^A\\."}, ""},
		{"unambiguous", []string{"--name", "^Only$"}, ""},
		{"function and one method", []string{"--name", "^Free2?$"}, ""},
		{"browsing several ambiguous names", []string{"--name", "^(Open|Close)$", "-k", "method"}, ""},
		{"no name filter", []string{"-k", "method"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, stderr, code := run(t, root, tc.args...)
			want := tc.stderr
			if tc.name == "limit does not hide it" {
				want = "zazat: --limit 1: definition 1 of 2 shown; add --skip 1 to continue, narrow with PATH, --kind or --name, raise --limit, or use --no-limit (fields need -k field)\n" + "zazat: Open is defined in 2 containers: A, B; add --in TYPE to pick one\n"
			}
			if code != 0 || stderr != want {
				t.Errorf("code=%d stderr=%q want %q", code, stderr, want)
			}
		})
	}
}

func TestAmbiguityNoticeCountsDistinctContainers(t *testing.T) {
	root := project(t, map[string]string{
		"x/a.go": "package x\ntype T struct{}\nfunc (T) Run() {}\n",
		"y/a.go": "package y\ntype T struct{}\nfunc (T) Run() {}\n",
	})
	out, stderr, code := run(t, root, "--name", "^Run$")
	if code != 0 || stderr != "" || len(lines(out)) != 2 {
		t.Errorf("%d %q %q", code, stderr, out)
	}
}

func TestHintsOrder(t *testing.T) {
	root := project(t, map[string]string{"a.go": hintsGo, "bad.go": "package p\nfunc (\n// Open\n"})
	_, stderr, _ := run(t, root, "--name", "^Open$", "--limit", "1", "--no-signature")
	want := []string{"zazat: --limit 1: definition 1 of 2 shown", "zazat: Open is defined in 2 containers", "zazat: warning: syntax errors"}
	last := -1
	for _, w := range want {
		i := strings.Index(stderr, w)
		if i <= last {
			t.Fatalf("order of %q in %q", w, stderr)
		}
		last = i
	}
}
