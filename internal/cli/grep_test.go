package cli

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const grepPy = `class C:
    attr = "hit attr"

    def m(self):
        """Summary.
        hit doc
        more
        """
        def local():
            return "hit local"

    def n(self):
        pass
`

func TestGrepAttribution(t *testing.T) {
	root := project(t, map[string]string{"a.py": grepPy})
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"--grep", "hit"}, []string{
			"a.py:1-13  class C", "2\t    attr = \"hit attr\"",
			"a.py:4-10  def m(self)", "6\t        hit doc", "10\t            return \"hit local\"",
		}},
		{[]string{"--grep", "hit attr", "-k", "field,type"}, []string{"a.py:2  [C] attr", "2\t    attr = \"hit attr\""}},
		{[]string{"--grep", "hit", "--name", "^C$"}, []string{
			"a.py:1-13  class C", "2\t    attr = \"hit attr\"", "6\t        hit doc", "10\t            return \"hit local\"",
		}},
		{[]string{"--grep", "HIT DOC", "-i", "--doc"}, []string{"a.py:4-10  [C] def m(self)", "6\t        hit doc"}},
		{[]string{"a.py:4", "--grep", "hit"}, []string{"4-10  [C] def m(self)", "6\t        hit doc", "10\t            return \"hit local\""}},
		{[]string{"a.py:1", "--grep", "hit doc"}, []string{"1-13  class C", "6\t        hit doc"}},
	} {
		out, stderr, code := run(t, root, tc.args...)
		if code != 0 || stderr != "" {
			t.Errorf("%v: %d %q", tc.args, code, stderr)
		}
		expectLines(t, out, tc.want...)
	}
}

func TestGrepGoCommentsClosuresAndCR(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\r\n// hit outside\r\n\r\n// A hit docs\r\nfunc A() {\r\n\tf := func() { println(\"hit\") }\r\n}\r\n"})
	for _, tc := range []struct {
		args []string
		head string
	}{
		{[]string{"--grep", "hit"}, "a.go:5-7  func A()"},
		{[]string{"--grep", "hit", "--doc"}, "a.go:4-7  func A()"},
	} {
		out, stderr, code := run(t, root, tc.args...)
		if code != 0 || stderr != "" {
			t.Errorf("%v: %d %q", tc.args, code, stderr)
		}
		expectLines(t, out, tc.head, "4\t// A hit docs", "6\t\tf := func() { println(\"hit\") }")
		if strings.Contains(out, "\r") {
			t.Errorf("CR in %q", out)
		}
	}
	for _, args := range [][]string{{"--grep", "outside"}, {"--grep", "absent"}, {"--grep", "^$"}} {
		out, stderr, code := run(t, root, args...)
		if code != 1 || out != "" || stderr != noMatchingDefinitionsNotice+"\n" {
			t.Errorf("%v: %d %q %q", args, code, out, stderr)
		}
	}
}

func TestGrepTypeKindMethodBodies(t *testing.T) {
	root := project(t, map[string]string{
		"a.go": "package p\ntype T struct{}\n\nfunc (T) M() {\n\tprintln(\"hit\")\n}\n",
		"b.py": "class C:\n    def m(self):\n        return \"hit\"\n",
		"c.ts": "class D {\n  m() {\n    return \"hit\";\n  }\n}\n",
	})
	out, stderr, code := run(t, root, "--grep", "hit", "-k", "type")
	if code != 0 || stderr != "" {
		t.Errorf("%d %q", code, stderr)
	}
	expectLines(t, out,
		"b.py:1-3  class C", "3\t        return \"hit\"",
		"c.ts:1-5  class D", "3\t    return \"hit\";",
	)
}

func TestGrepSharedExtents(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\ntype T struct {\n\tF, G int // hit\n}\n"})
	out, _, code := run(t, root, "--grep", "hit", "-k", "field")
	if code != 0 {
		t.Fatal(code)
	}
	expectLines(t, out, "a.go:3  [T] F int", "3\t\tF, G int // hit", "a.go:3  [T] G int")
	out, _, _ = run(t, root, "--grep", "hit", "-k", "field", "--json")
	if strings.Count(out, `"matches":[{"line":3,"text":"\tF, G int // hit"}]`) != 2 {
		t.Error(out)
	}
	out, _, _ = run(t, root, "--json")
	if strings.Contains(out, `"matches"`) {
		t.Error(out)
	}
}

func TestGrepNestedDefinitionsKeepOwnLines(t *testing.T) {
	root := project(t, map[string]string{"a.py": "class C:\n    x = 1  # hit\n    def m(self):\n        pass  # hit\n"})
	out, _, _ := run(t, root, "--grep", "hit", "--json")
	rows := lines(out)
	if len(rows) != 2 {
		t.Fatal(out)
	}
	for i, want := range []int{2, 4} {
		var row struct{ Matches []match }
		if err := json.Unmarshal([]byte(rows[i]), &row); err != nil || len(row.Matches) != 1 || row.Matches[0].Line != want {
			t.Errorf("row %d: %v %s", i, err, rows[i])
		}
	}
}

const (
	grepCapNotice   = "zazat: matching lines cut at 10 per definition; %d definitions shown without all matching lines; use a narrower --grep, PATH:LINE --body for a whole definition, or --no-limit\n"
	grepTotalNotice = "zazat: matching lines cut at 1000 lines; %d definitions shown without all matching lines; narrow with PATH, --kind, --name or --grep, or use --no-limit\n"
)

func TestGrepPerDefinitionCap(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def a():\n" + strings.Repeat("    pass\n", 20) + "def b():\n" + strings.Repeat("    pass\n", 10) + "def c():\n" + strings.Repeat("    pass\n", 11)})
	out, stderr, code := run(t, root, "--grep", "pass", "--name", "^[ac]$")
	rows := lines(out)
	if code != 0 || stderr != fmt.Sprintf(grepCapNotice, 2) || len(rows) != 2*(1+10+1) {
		t.Fatalf("%d %q %d rows", code, stderr, len(rows))
	}
	if rows[11] != "\t... 10 more matching lines" || rows[23] != "\t... 1 more matching line" {
		t.Errorf("markers: %q %q", rows[11], rows[23])
	}
	out, stderr, code = run(t, root, "--grep", "pass", "--name", "^b$")
	if code != 0 || stderr != "" || len(lines(out)) != 11 {
		t.Errorf("exactly 10: %d %q %d", code, stderr, len(lines(out)))
	}
	out, stderr, code = run(t, root, "--grep", "pass", "--name", "^a$", "--no-limit")
	if code != 0 || stderr != "" || len(lines(out)) != 21 || strings.Contains(out, "more matching") {
		t.Errorf("no limit: %d %q %d", code, stderr, len(lines(out)))
	}
}

func TestGrepPerDefinitionCapJSON(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def a():\n" + strings.Repeat("    pass\n", 12) + "def b():\n    pass\n"})
	out, stderr, code := run(t, root, "--grep", "pass", "--json")
	rows := lines(out)
	if code != 0 || stderr != fmt.Sprintf(grepCapNotice, 1) || len(rows) != 2 {
		t.Fatalf("%d %q %q", code, stderr, out)
	}
	var a, b struct {
		Matches        []match
		MatchesOmitted int `json:"matches_omitted"`
	}
	if err := json.Unmarshal([]byte(rows[0]), &a); err != nil || len(a.Matches) != 10 || a.MatchesOmitted != 2 {
		t.Errorf("a: %v %d %d", err, len(a.Matches), a.MatchesOmitted)
	}
	if err := json.Unmarshal([]byte(rows[1]), &b); err != nil || len(b.Matches) != 1 || strings.Contains(rows[1], "matches_omitted") {
		t.Errorf("b: %v %s", err, rows[1])
	}
	out, _, _ = run(t, root, "--grep", "pass", "--json", "--no-limit")
	if strings.Contains(out, "matches_omitted") || strings.Count(out, `"line"`) != 13 {
		t.Error(out)
	}
}

func manyDefs(count, lines int) string {
	var src strings.Builder
	for i := range count {
		fmt.Fprintf(&src, "def f%03d():\n%s", i, strings.Repeat("    pass\n", lines))
	}
	return src.String()
}

func TestGrepLimits(t *testing.T) {
	root := project(t, map[string]string{"a.py": manyDefs(100, 10) + "def tail():\n    pass\n    pass\n"})
	out, stderr, code := run(t, root, "--grep", "pass", "--limit", "100")
	if code != 0 || strings.Contains(stderr, "matching lines cut") || len(lines(out)) != 1100 {
		t.Errorf("exact budget: %d %q %d", code, stderr, len(lines(out)))
	}
	out, stderr, code = run(t, root, "--grep", "pass", "--limit", "101")
	if code != 0 || stderr != fmt.Sprintf(grepTotalNotice, 1) || !strings.HasSuffix(out, "a.py:1101-1103  def tail()\n") {
		t.Errorf("text: %d %q %q", code, stderr, out[max(len(out)-80, 0):])
	}
	_, stderr, code = run(t, root, "--grep", "pass", "--limit", "101", "--body")
	if code != 0 || stderr != "zazat: --grep prints matching lines, not bodies; use PATH:LINE --body for whole bodies\n"+fmt.Sprintf(grepTotalNotice, 1) {
		t.Errorf("body and cut notices: %d %q", code, stderr)
	}
	out, stderr, code = run(t, root, "--grep", "pass", "--limit", "101", "--json")
	rows := lines(out)
	if code != 0 || stderr != fmt.Sprintf(grepTotalNotice, 1) || len(rows) != 101 || strings.Contains(rows[100], `"matches"`) || !strings.Contains(rows[99], `"matches"`) {
		t.Errorf("json: %d %q %d", code, stderr, len(rows))
	}
	out, stderr, code = run(t, root, "--grep", "pass", "--no-limit")
	if code != 0 || stderr != "" || len(lines(out)) != 101+1002 {
		t.Errorf("no limit: %d %q %d", code, stderr, len(lines(out)))
	}
	out, stderr, code = run(t, root, "--grep", "def f00[01]", "--limit", "1")
	if code != 0 || stderr != "zazat: showing 1 of 2 definitions (1 omitted); narrow with PATH, --kind or --name, raise with --limit N, or use --no-limit (fields need -k field)\n" {
		t.Errorf("limit: %d %q", code, stderr)
	}
	expectLines(t, out, "a.py:1-11  def f000()", "1\tdef f000():")
}

func TestGrepDefaultLimitIs50(t *testing.T) {
	var src strings.Builder
	for i := range 60 {
		fmt.Fprintf(&src, "def f%02d(): pass\n", i)
	}
	root := project(t, map[string]string{"a.py": src.String()})
	out, stderr, code := run(t, root, "--grep", "pass")
	if code != 0 || len(lines(out)) != 100 || stderr != "zazat: showing 50 of 60 definitions (10 omitted); narrow with PATH, --kind or --name, raise with --limit N, or use --no-limit (fields need -k field)\n" {
		t.Errorf("default: %d %d %q", code, len(lines(out)), stderr)
	}
	out, stderr, _ = run(t, root, "--grep", "pass", "--limit", "60")
	if len(lines(out)) != 120 || stderr != "" {
		t.Errorf("explicit: %d %q", len(lines(out)), stderr)
	}
	out, stderr, _ = run(t, root, "--grep", "pass", "--no-limit")
	if len(lines(out)) != 120 || stderr != "" {
		t.Errorf("no limit: %d %q", len(lines(out)), stderr)
	}
}

func TestGrepSharedExtentsAfterCut(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\n" + goFuncs(100, 10) + "type T struct {\n\tF, G int // hit\n}\n"})
	out, stderr, code := run(t, root, "--grep", "hit", "-k", "function,field", "--limit", "200")
	if code != 0 || stderr != fmt.Sprintf(grepTotalNotice, 2) || !strings.HasSuffix(out, "a.go:1203  [T] F int\na.go:1203  [T] G int\n") {
		t.Errorf("%d %q %q", code, stderr, out[max(len(out)-100, 0):])
	}
}

func goFuncs(count, hits int) string {
	var src strings.Builder
	for i := range count {
		fmt.Fprintf(&src, "func F%03d() {\n%s}\n", i, strings.Repeat("\t// hit\n", hits))
	}
	return src.String()
}

func TestGrepBodyFlags(t *testing.T) {
	root := project(t, map[string]string{"a.py": grepPy})
	const notice = "zazat: --grep prints matching lines, not bodies; use PATH:LINE --body for whole bodies\n"
	for _, asJSON := range []bool{false, true} {
		args := []string{"--grep", "hit"}
		if asJSON {
			args = append(args, "--json")
		}
		wantOut, wantErr, wantCode := run(t, root, args...)
		if wantErr != "" || wantCode != 0 {
			t.Fatalf("baseline: %d %q", wantCode, wantErr)
		}
		for _, flags := range [][]string{{"--body"}, {"--numbered-body"}, {"--body", "--numbered-body"}} {
			out, stderr, code := run(t, root, append(append([]string{}, args...), flags...)...)
			if out != wantOut || stderr != notice || code != wantCode {
				t.Errorf("%v %v: %d %q %q", args, flags, code, stderr, out)
			}
		}
	}
	out, stderr, code := run(t, root, "--grep", "absent", "--body")
	if out != "" || stderr != notice+noMatchingDefinitionsNotice+"\n" || code != 1 {
		t.Errorf("no match: %d %q %q", code, stderr, out)
	}
	out, stderr, code = run(t, root, "--grep", "[", "--body")
	if out != "" || code != 2 || !strings.Contains(stderr, "invalid regexp for --grep:") || strings.Contains(stderr, notice) {
		t.Errorf("invalid regexp: %d %q %q", code, stderr, out)
	}
	_, stderr, code = run(t, root, "--grep", "hit", "--body", "--limit", "1")
	if code != 0 || !strings.HasPrefix(stderr, notice+"zazat: showing ") {
		t.Errorf("limit notice: %d %q", code, stderr)
	}
	out, stderr, code = run(t, root, "a.py:99", "--grep", "hit", "--body")
	if out != "" || code != 2 || !strings.HasPrefix(stderr, notice) || !strings.Contains(stderr, "line out of range") || strings.Contains(stderr, noMatchingDefinitionsNotice) {
		t.Errorf("range error: %d %q %q", code, stderr, out)
	}
}

func TestGrepErrorsAndParsing(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\nfunc A() {}\n", "bad.go": "package p\nfunc (\n"})
	for _, tc := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"--grep", ""}, "zazat: --grep requires a non-empty regexp\n", 2},
		{[]string{"--grep", "["}, "invalid regexp for --grep: ", 2},
		{[]string{"a.go:99", "--grep", "absent"}, "line out of range", 2},
		{[]string{"a.go:1", "--grep", "absent"}, "no enclosing definition", 1},
	} {
		out, stderr, code := run(t, root, tc.args...)
		if code != tc.code || out != "" || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: %d %q %q", tc.args, code, out, stderr)
		}
	}
	_, stderr, code := run(t, root, "--grep", "func A")
	if code != 0 || stderr != "" {
		t.Errorf("unmatched files are not parsed: %d %q", code, stderr)
	}
}

func TestGrepLongLine(t *testing.T) {
	a := strings.Repeat("a", 2000)
	line := "\ts := \"" + a + "hit" + a + "\""
	root := project(t, map[string]string{"a.go": "package p\nfunc A() {\n" + line + "\n}\nfunc B() {\n" + line + "\n}\n"})
	window := "[... 1509 bytes omitted (--no-limit)]" + a[:498] + "hit" + a[:499] + "[... 1502 bytes omitted (--no-limit)]"
	out, stderr, code := run(t, root, "--grep", "hit", "--name", "^A$")
	if code != 0 || stderr != clipNotice(1) {
		t.Errorf("text: %d %q", code, stderr)
	}
	expectLines(t, out, "a.go:2-4  func A()", "3\t"+window)
	out, stderr, _ = run(t, root, "--grep", "hit", "--json")
	var row struct{ Matches []jsonMatch }
	if err := json.Unmarshal([]byte(lines(out)[0]), &row); err != nil || stderr != clipNotice(2) ||
		!reflect.DeepEqual(row.Matches, []jsonMatch{{match{3, window}, 3011}}) ||
		!strings.Contains(out, `omitted (--no-limit)]","text_bytes_omitted":3011}]`) {
		t.Errorf("json: %v %q %s", err, stderr, out)
	}
	out, stderr, _ = run(t, root, "--grep", "hit", "--name", "^A$", "--no-limit")
	if stderr != "" || !strings.Contains(out, "3\t"+line+"\n") {
		t.Errorf("no limit: %q", stderr)
	}
	out, _, _ = run(t, root, "--grep", "hit", "--json", "--no-limit")
	if strings.Contains(out, "text_bytes_omitted") {
		t.Error("json no limit reports omitted bytes")
	}
	_, stderr, _ = run(t, root, "--grep", "hit", "--limit", "1", "--body")
	if want := "zazat: --grep prints matching lines, not bodies; use PATH:LINE --body for whole bodies\n" +
		"zazat: showing 1 of 2 definitions (1 omitted); narrow with PATH, --kind or --name, raise with --limit N, or use --no-limit (fields need -k field)\n" +
		clipNotice(1); stderr != want {
		t.Errorf("notice order: %q", stderr)
	}
}

func TestGrepLongLineSharedExtents(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\ntype T struct {\n\tF, G int // " + strings.Repeat("a", 1500) + " hit\n}\n"})
	out, stderr, _ := run(t, root, "--grep", "hit", "-k", "field")
	if stderr != clipNotice(1) || strings.Count(out, "bytes omitted") != 1 {
		t.Errorf("text: %q %q", stderr, out)
	}
	_, stderr, _ = run(t, root, "--grep", "hit", "-k", "field", "--json")
	if stderr != clipNotice(2) {
		t.Errorf("json: %q", stderr)
	}
}

func TestGrepLongLineCRLFIgnoreCase(t *testing.T) {
	a := strings.Repeat("a", 2000)
	root := project(t, map[string]string{"a.go": "package p\r\nfunc A() {\r\n\ts := \"" + a + "hit" + a + "\"\r\n}\r\n"})
	out, stderr, code := run(t, root, "--grep", "HIT", "-i")
	if code != 0 || stderr != clipNotice(1) {
		t.Errorf("%d %q", code, stderr)
	}
	expectLines(t, out, "a.go:2-4  func A()", "3\t[... 1509 bytes omitted (--no-limit)]"+a[:498]+"hit"+a[:499]+"[... 1502 bytes omitted (--no-limit)]")
}
