package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

func goSource(names ...string) string {
	var b strings.Builder
	b.WriteString("package p\n")
	for _, name := range names {
		fmt.Fprintf(&b, "func %s() {}\n", name)
	}
	return b.String()
}

func numberedNames(n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("F%03d", i)
	}
	return names
}

var skipHint = regexp.MustCompile(`add --skip (\d+) to continue`)

func nextSkip(t *testing.T, stderr string) int {
	t.Helper()
	m := skipHint.FindStringSubmatch(stderr)
	if m == nil {
		return -1
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func TestListingBudgetExactFit(t *testing.T) {
	root := project(t, map[string]string{"a.go": goSource(numberedNames(40)...)})
	full, _, _ := run(t, root, "--no-limit")
	rows := lines(full)
	prefix := strings.Join(rows[:12], "\n") + "\n"
	for _, tc := range []struct {
		budget, shown int
	}{{len(prefix), 12}, {len(prefix) + 1, 12}, {len(prefix) - 1, 11}} {
		out, stderr, code := runBudget(t, tc.budget, root)
		want := fmt.Sprintf("zazat: output cut at %d bytes: definitions 1-%d of 40 shown; add --skip %d to continue, narrow with PATH, --kind or --name, or use --no-limit (fields need -k field)\n", tc.budget, tc.shown, tc.shown)
		if code != 0 || stderr != want || out != strings.Join(rows[:tc.shown], "\n")+"\n" {
			t.Errorf("budget %d: code=%d stderr=%q out=%q", tc.budget, code, stderr, out)
		}
	}
	out, stderr, code := runBudget(t, len(full), root)
	if code != 0 || stderr != "" || out != full {
		t.Errorf("whole output at exact budget: %d %q", code, stderr)
	}
}

func TestDefaultBudget(t *testing.T) {
	root := project(t, map[string]string{"a.go": goSource(numberedNames(1000)...)})
	full, _, _ := run(t, root, "--no-limit")
	var pages []string
	for skip := 0; skip >= 0; {
		out, stderr, code := run(t, root, "--skip", strconv.Itoa(skip))
		if code != 0 || len(out) > outputBudget || !strings.HasPrefix(stderr, "zazat: output cut at 16000 bytes: definitions ") && stderr != "" {
			t.Fatalf("skip %d: code=%d %d bytes stderr=%q", skip, code, len(out), stderr)
		}
		if next := nextSkip(t, stderr); next >= 0 && len(out)+len(lines(full)[next])+1 <= outputBudget {
			t.Fatalf("skip %d: stopped before a row that fits", skip)
		}
		pages = append(pages, out)
		skip = nextSkip(t, stderr)
	}
	if strings.Join(pages, "") != full || len(pages) < 2 {
		t.Errorf("%d pages do not add up to the whole output", len(pages))
	}
}

func TestBodyBudgetSeparatorsAndHeadingOnlyRows(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\nfunc A() {\n\ta()\n}\nfunc B() {\n\tb()\n}\nfunc C() {}\n"})
	full, _, _ := run(t, root, "--numbered-body", "--no-limit")
	two := len("a.go:2-4  func A()\n2\tfunc A() {\n3\t\ta()\n4\t}\n\na.go:5-7  func B()\n5\tfunc B() {\n6\t\tb()\n7\t}\n")
	if full[:two] != "a.go:2-4  func A()\n2\tfunc A() {\n3\t\ta()\n4\t}\n\na.go:5-7  func B()\n5\tfunc B() {\n6\t\tb()\n7\t}\n" {
		t.Fatalf("fixture: %q", full)
	}
	out, stderr, _ := runBudget(t, two, root, "--numbered-body")
	if out != full[:two] || stderr != fmt.Sprintf("zazat: output cut at %d bytes: definitions 1-2 of 3 shown; add --skip 2 to continue, narrow with PATH, --kind or --name, or use --no-limit (fields need -k field)\n", two) {
		t.Errorf("exact: %q %q", out, stderr)
	}
	out, stderr, _ = runBudget(t, two-1, root, "--numbered-body")
	want := "a.go:2-4  func A()\n2\tfunc A() {\n3\t\ta()\n4\t}\n\na.go:5-7  func B()\n\na.go:8  func C()\n"
	if out != want || stderr != fmt.Sprintf("zazat: output cut at %d bytes: definitions 1-3 of 3 shown, 2 without full body; add --skip 1 to continue, narrow with PATH, --kind or --name, or use --no-limit\n", two-1) {
		t.Errorf("one byte short: %q %q", out, stderr)
	}
}

func TestFirstRowOverBudget(t *testing.T) {
	var calls strings.Builder
	for i := range 20 {
		fmt.Fprintf(&calls, "\tcall%02d()\n", i)
	}
	root := project(t, map[string]string{"a.go": "package p\nfunc A() {\n" + calls.String() + "}\nfunc B() {}\n"})
	head := "a.go:2-23  func A()\n"
	two := head + "func A() {\n\tcall00()\n"
	for _, tc := range []struct {
		name   string
		args   []string
		budget int
		want   string
	}{
		{"text", []string{"--body"}, len(two + "... lines 4-23 omitted (--no-limit)\n"), two + "... lines 4-23 omitted (--no-limit)\n"},
		{"text one byte short", []string{"--body"}, len(two+"... lines 4-23 omitted (--no-limit)\n") - 1, head + "func A() {\n... lines 3-23 omitted (--no-limit)\n"},
		{"numbered", []string{"--numbered-body"}, len(head + "2\tfunc A() {\n\t... lines 3-23 omitted (--no-limit)\n"), head + "2\tfunc A() {\n\t... lines 3-23 omitted (--no-limit)\n"},
		{"oversize heading", []string{"--body"}, 5, head + "... lines 2-23 omitted (--no-limit)\n"},
		{"oversize listing heading", nil, 5, head},
		{"grep", []string{"--grep", "call"}, len(head + "3\t\tcall00()\n\t... 19 more matching lines\n"), head + "3\t\tcall00()\n\t... 19 more matching lines\n"},
		{"grep oversize heading", []string{"--grep", "call"}, 5, head + "\t... 20 more matching lines\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := runBudget(t, tc.budget, root, tc.args...)
			notice := "definition 1 of 2 shown"
			if tc.args != nil && tc.args[0] == "--grep" {
				notice = "definition 1 of 1 shown, 1 without all matching lines; narrow with PATH"
			}
			if code != 0 || out != tc.want || !strings.Contains(stderr, notice) {
				t.Errorf("code=%d out=%q stderr=%q", code, out, stderr)
			}
		})
	}
	out, _, _ := runBudget(t, 400, root, "--json", "--body")
	var row struct {
		Body             *string
		BodyLinesOmitted int `json:"body_lines_omitted"`
	}
	if err := json.Unmarshal([]byte(out), &row); err != nil || row.Body == nil || row.BodyLinesOmitted == 0 ||
		row.BodyLinesOmitted+strings.Count(*row.Body, "\n")+1 != 22 || len(out) > 400 || len(out)+len(`\n\tcall00()`) <= 400 {
		t.Errorf("json: %v %d %s", err, len(out), out)
	}
	out, _, _ = runBudget(t, 5, root, "--json", "--body")
	if !strings.Contains(out, `"body":"","body_lines_omitted":22}`) {
		t.Errorf("json oversize: %s", out)
	}
	out, _, _ = runBudget(t, 5, root, "--json", "--grep", "call")
	if !strings.Contains(out, `"doc_start_line":2,"matches_omitted":20}`) {
		t.Errorf("json grep oversize: %s", out)
	}
}

func TestBodyBudgetContinuesAfterPartialDefinition(t *testing.T) {
	src := "class A:\n    def early(self):\n        pass\n" + strings.Repeat("    x = 1\n", 20) + "    def crossing(self):\n" + strings.Repeat("        pass\n", 20) + "    def late(self):\n        pass\n"
	root := project(t, map[string]string{"a.py": src})
	full, _, _ := run(t, root, "-k", "type,method", "--body", "--no-limit")
	cut := strings.Index(full, "    def crossing(self):\n")
	marker := "... lines 24-46 omitted (--no-limit)\n"
	out, stderr, code := runBudget(t, cut+len(marker), root, "-k", "type,method", "--body")
	if code != 0 || out != full[:cut]+marker || !strings.Contains(stderr, "definition 1 of 4 shown, 1 without full body; add --skip 2 to continue") {
		t.Fatalf("code=%d stderr=%q out=%q", code, stderr, out)
	}
	out, _, _ = runBudget(t, cut+len(marker), root, "-k", "type,method", "--body", "--skip", "2")
	if !strings.HasPrefix(out, "a.py:24-44  [A] def crossing(self)\n    def crossing(self):\n") {
		t.Errorf("skipped parent leaves the container and the body: %q", out)
	}
}

func TestBudgetDedupeRowsAreComplete(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\ntype T struct {\n\tA int\n\tB int\n}\n"})
	full, _, _ := run(t, root, "-k", "type,field", "--body", "--no-limit")
	out, stderr, _ := runBudget(t, len(full)-1, root, "-k", "type,field", "--body")
	if out != strings.TrimSuffix(full, "\na.go:4  B int\n") || stderr != fmt.Sprintf("zazat: output cut at %d bytes: definitions 1-2 of 3 shown; add --skip 2 to continue, narrow with PATH, --kind or --name, or use --no-limit\n", len(full)-1) {
		t.Errorf("%q %q", out, stderr)
	}
}

func TestBudgetOmittedChildOfWholeBodyContinues(t *testing.T) {
	root := project(t, map[string]string{"a.py": "class A:\n    def m(self):\n        pass\n"})
	whole := "a.py:1-3  class A\nclass A:\n    def m(self):\n        pass\n"
	out, stderr, _ := runBudget(t, len(whole), root, "-k", "type,method", "--body")
	if out != whole || stderr != fmt.Sprintf("zazat: output cut at %d bytes: definition 1 of 2 shown; add --skip 1 to continue, narrow with PATH, --kind or --name, or use --no-limit\n", len(whole)) {
		t.Errorf("%q %q", out, stderr)
	}
}

func TestBudgetHeadingOnlyParentElidesContainer(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def f(): pass\nclass A:\n" + strings.Repeat("    x = 1\n", 50) + "    def m(self): pass\n"})
	out, _, _ := runBudget(t, 100, root, "-k", "function,type,method", "--body")
	if out != "a.py:1  def f()\ndef f(): pass\n\na.py:2-53  class A\n\na.py:53  def m(self)\n" {
		t.Errorf("%q", out)
	}
}

func TestBudgetDeterministicAcrossWorkers(t *testing.T) {
	files := map[string]string{}
	for i := range 40 {
		files[fmt.Sprintf("d%d/f%02d.go", i%3, i)] = fmt.Sprintf("package p\nfunc A%d() {\n\t// hit\n\t// hit\n}\n", i)
	}
	root := project(t, files)
	original := runtime.GOMAXPROCS(0)
	t.Cleanup(func() { runtime.GOMAXPROCS(original) })
	for _, mode := range [][]string{nil, {"--body"}, {"--grep", "hit"}, {"--json", "--body"}, {"--json", "--grep", "hit"}} {
		runtime.GOMAXPROCS(1)
		wantOut, wantErr, _ := runBudget(t, 700, root, mode...)
		runtime.GOMAXPROCS(original)
		if out, stderr, _ := runBudget(t, 700, root, mode...); out != wantOut || stderr != wantErr {
			t.Errorf("%v differs between worker counts", mode)
		}
	}
}

func TestBudgetKeepsAmbiguityHint(t *testing.T) {
	root := project(t, map[string]string{
		"a.py": "class A:\n    def run(self): pass\n",
		"z.py": "class Z:\n    def run(self): pass\n",
	})
	out, stderr, _ := runBudget(t, 10, root, "--name", "^run$")
	if lines(out)[0] != "a.py:2  [A] def run(self)" || !strings.Contains(stderr, "zazat: run is defined in 2 containers: A, Z") {
		t.Errorf("%q %q", out, stderr)
	}
}

func TestBudgetCRLFCountsLikeLF(t *testing.T) {
	body := "package p\nfunc A() {\n\ta()\n\tb()\n}\nfunc B() {}\n"
	lf := project(t, map[string]string{"a.go": body})
	crlf := project(t, map[string]string{"a.go": strings.ReplaceAll(body, "\n", "\r\n")})
	for budget := 20; budget < 80; budget += 7 {
		a, aerr, _ := runBudget(t, budget, lf, "--body")
		b, berr, _ := runBudget(t, budget, crlf, "--body")
		if a != b || aerr != berr {
			t.Errorf("budget %d: %q != %q", budget, a, b)
		}
	}
}

func TestSkip(t *testing.T) {
	root := project(t, map[string]string{"a.py": "class A:\n    def m(self): pass\ndef f(): pass\n"})
	for _, tc := range []struct {
		args   []string
		code   int
		out    string
		stderr string
	}{
		{[]string{"--skip", "0"}, 0, "a.py:1-2  class A\na.py:2  def m(self)\na.py:3  def f()\n", ""},
		{[]string{"--skip", "1"}, 0, "a.py:2  [A] def m(self)\na.py:3  def f()\n", ""},
		{[]string{"--skip", "1", "--limit", "1"}, 0, "a.py:2  [A] def m(self)\n", "zazat: --limit 1: definition 2 of 3 shown; add --skip 2 to continue, narrow with PATH, --kind or --name, raise --limit, or use --no-limit (fields need -k field)\n"},
		{[]string{"--skip", "2", "--no-limit"}, 0, "a.py:3  def f()\n", ""},
		{[]string{"--skip", "3"}, 1, "", "zazat: --skip 3 skips all 3 definitions\n"},
		{[]string{"--skip", "-1"}, 2, "", "zazat: --skip must be 0 or more\n"},
		{[]string{"--skip", "x"}, 2, "", ""},
		{[]string{"--name", "absent", "--skip", "2"}, 1, "", "zazat: no definitions found\n"},
	} {
		out, stderr, code := run(t, root, tc.args...)
		if code != tc.code || out != tc.out || tc.stderr != "" && stderr != tc.stderr || stderr == "" && code == 2 {
			t.Errorf("%v: code=%d out=%q stderr=%q", tc.args, code, out, stderr)
		}
	}
}

func TestGrepSameRangeGroupSplitAcrossPages(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\nfunc A() {\n\t// hit\n}\ntype T struct {\n\tF, G int // hit\n}\n"})
	full, _, _ := run(t, root, "--grep", "hit", "-k", "function,field", "--no-limit")
	g := "a.go:6  [T] G int\n"
	out, stderr, _ := runBudget(t, len(full)-1, root, "--grep", "hit", "-k", "function,field")
	if out != strings.TrimSuffix(full, g) || nextSkip(t, stderr) != 2 {
		t.Fatalf("%q %q", out, stderr)
	}
	out, _, _ = runBudget(t, len(full)-1, root, "--grep", "hit", "-k", "function,field", "--skip", "2")
	if out != "a.go:6  [T] G int\n6\t\tF, G int // hit\n" {
		t.Errorf("%q", out)
	}
	short := len(full) - len("6\t\tF, G int // hit\n")
	out, stderr, _ = runBudget(t, short, root, "--grep", "hit", "-k", "function,field")
	if out != "a.go:2-4  func A()\n3\t\t// hit\na.go:6  [T] F int\na.go:6  [T] G int\n" ||
		!strings.Contains(stderr, "definitions 1-3 of 3 shown, 1 without all matching lines; add --skip 1 to continue") {
		t.Errorf("group heading-only and counted once: %q %q", out, stderr)
	}
}

func grepFixture(counts ...int) string {
	var b strings.Builder
	b.WriteString("package p\n")
	for i, n := range counts {
		fmt.Fprintf(&b, "func F%d() {\n%s}\n", i, strings.Repeat("\t// hit\n", n))
	}
	b.WriteString("type T struct {\n\tF, G int // hit\n}\n")
	return b.String()
}

func capText(full string, c int) string {
	var b strings.Builder
	shown, total := 0, 0
	flush := func() {
		if total > shown {
			b.WriteString(moreMatchesMarker(total - shown))
		}
		shown, total = 0, 0
	}
	for _, line := range lines(full) {
		if line[0] >= '0' && line[0] <= '9' && strings.Contains(line, "\t") && !strings.Contains(line, "  ") {
			total++
			if shown < c {
				shown++
				b.WriteString(line + "\n")
			}
			continue
		}
		flush()
		b.WriteString(line + "\n")
	}
	flush()
	return b.String()
}

func TestGrepWaterFillingMatchesReference(t *testing.T) {
	root := project(t, map[string]string{"a.go": grepFixture(3, 12, 25, 40, 11)})
	args := []string{"--grep", "hit", "-k", "function,field"}
	full, _, _ := run(t, root, append(args, "--no-limit")...)
	if out, stderr, _ := run(t, root, args...); out != full || stderr != "" {
		t.Fatalf("narrow query is not capped: %q", stderr)
	}
	for budget := len(capText(full, 10)); budget <= len(full); budget += 3 {
		c := 10
		for k := 11; k <= 40; k++ {
			if len(capText(full, k)) <= budget {
				c = k
			}
		}
		out, _, _ := runBudget(t, budget, root, args...)
		if want := capText(full, c); out != want {
			t.Fatalf("budget %d: cap %d differs:\n%s\nwant:\n%s", budget, c, out, want)
		}
	}
	out, stderr, _ := runBudget(t, len(capText(full, 10))-1, root, args...)
	if !strings.HasSuffix(out, "\t... 1 more matching line\na.go:104  [T] F int\n104\t\tF, G int // hit\n") || !strings.Contains(out, "\t... 30 more matching lines\n") ||
		!strings.Contains(stderr, "definitions 1-6 of 7 shown, 4 without all matching lines; add --skip 6 to continue, pass a heading's path:start-end as PATH for more lines of one definition") {
		t.Errorf("below the floor: %q %q", out, stderr)
	}
}

func TestGrepWaterFillingJSON(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def a():\n" + strings.Repeat("    pass\n", 12) + "def b():\n    pass\n"})
	full, _, _ := run(t, root, "--grep", "pass", "--json", "--no-limit")
	for _, tc := range []struct{ budget, shown, omitted int }{{len(full), 12, 0}, {len(full) - 1, 11, 1}, {len(full) - 11, 10, 2}} {
		out, stderr, _ := runBudget(t, tc.budget, root, "--grep", "pass", "--json")
		var a struct {
			Matches        []match
			MatchesOmitted int `json:"matches_omitted"`
		}
		rows := lines(out)
		if err := json.Unmarshal([]byte(rows[0]), &a); err != nil || len(rows) != 2 || len(a.Matches) != tc.shown || a.MatchesOmitted != tc.omitted || len(out) > tc.budget {
			t.Errorf("budget %d: %v %d %d %q", tc.budget, err, len(a.Matches), a.MatchesOmitted, stderr)
		}
	}
}

func TestGrepRowCostMatchesChunk(t *testing.T) {
	long := strings.Repeat("é", 700) + "hit"
	for _, asJSON := range []bool{false, true} {
		w := newSink(io.Discard, config{opts: &options{grep: regexp.MustCompile("hit")}, budget: 1 << 30, maxColumns: 1000, jsonOutput: asJSON}).(*grepWriter)
		d := &definition.Definition{Kind: "function", Name: "A", Path: "a.go", Signature: "func A()", Language: "go", StartLine: 1, EndLine: 40, DocStartLine: 1}
		var matches []match
		for i := range 15 {
			matches = append(matches, match{Line: i + 2, Text: fmt.Sprintf("\t// hit \"<%d>\" %s", i, long)})
		}
		w.write([]result{{d, matches}}, nil)
		r := &w.pending[0]
		for c := range 17 {
			if got, want := w.cost(r, c), len(w.grepChunk(r, min(c, r.total))); got != want {
				t.Errorf("json=%t c=%d: cost %d, chunk %d", asJSON, c, got, want)
			}
		}
	}
}

func TestGrepRetentionIsBounded(t *testing.T) {
	w := newSink(io.Discard, config{opts: &options{grep: regexp.MustCompile("x")}, budget: 400, maxColumns: 1000}).(*grepWriter)
	for i := range 100 {
		d := &definition.Definition{Name: "F", Path: "a.go", Signature: "func F()", StartLine: i*100 + 1, EndLine: i*100 + 60, DocStartLine: i*100 + 1}
		var matches []match
		for j := range 50 {
			matches = append(matches, match{Line: d.StartLine + j + 1, Text: "x"})
		}
		w.write([]result{{d, matches}}, nil)
	}
	if !w.floorFixed {
		t.Fatal("floor not fixed")
	}
	if len(w.pending) > 30 || w.unkept == 0 {
		t.Fatalf("kept %d rows, %d not kept", len(w.pending), w.unkept)
	}
	for _, r := range w.pending {
		if len(r.matches) > minMatchesPerDefinition {
			t.Fatalf("kept %d matches", len(r.matches))
		}
	}
	w.finish()
	if s := w.summary(); s.cutAt == 0 || s.shown == 0 || s.shown > len(w.pending)+30 {
		t.Errorf("%+v", s)
	}
}

func TestGrepNoLimitStreamsUncapped(t *testing.T) {
	root := project(t, map[string]string{"a.go": grepFixture(200, 200, 200, 200, 200, 200, 200, 200, 200, 200)})
	out, stderr, code := run(t, root, "--grep", "hit", "--no-limit")
	if code != 0 || stderr != "" || strings.Count(out, "\t// hit\n") != 2000 || strings.Contains(out, "more matching") {
		t.Errorf("%d %q", code, stderr)
	}
	out, stderr, _ = run(t, root, "--grep", "hit")
	if len(out) > outputBudget || !strings.Contains(stderr, "output cut at 16000 bytes") {
		t.Errorf("%d bytes %q", len(out), stderr)
	}
}

func TestMaxColumns(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\nfunc A() {\n\t// abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnopqrstuvwxyz0123456789\n}\n"})
	for _, tc := range []struct {
		args       []string
		code       int
		cut, error string
	}{
		{[]string{"--max-columns", "0"}, 0, "", ""},
		{[]string{"--max-columns", "5"}, 0, "lines cut at 5 bytes; 1 line shown", ""},
		{[]string{"--max-columns=5"}, 0, "lines cut at 5 bytes; 1 line shown", ""},
		{[]string{"--max-columns", "5", "--no-limit"}, 0, "lines cut at 5 bytes; 1 line shown", ""},
		{[]string{"--max-columns", "-1"}, 2, "", "zazat: --max-columns must be 0 or more\n"},
		{[]string{"--max-columns", "x"}, 2, "", "--max-columns"},
	} {
		out, stderr, code := run(t, root, append([]string{"--body"}, tc.args...)...)
		if code != tc.code || tc.cut != "" && !strings.Contains(stderr, tc.cut) || tc.cut == "" && tc.code == 0 && stderr != "" || tc.error != "" && !strings.Contains(stderr, tc.error) {
			t.Errorf("%v: %d %q %q", tc.args, code, out, stderr)
		}
		if tc.cut != "" && !strings.Contains(out, "\t// a[... 71 bytes omitted (--max-columns 0)]\n") {
			t.Errorf("%v: %q", tc.args, out)
		}
	}
	short := project(t, map[string]string{"a.go": "package p\nfunc A() {\n\t// abcdefghijklmnopqrstuvwxyz0123456789\n}\n"})
	out, stderr, _ := run(t, short, "--body", "--max-columns", "5")
	if !strings.Contains(out, "\t// abcdefghijklmnopqrstuvwxyz0123456789\n") || stderr != "" {
		t.Errorf("a cut no shorter than the line with its marker keeps it whole: %q %q", out, stderr)
	}
	out, stderr, _ = run(t, root, "--max-columns", "5")
	if strings.Contains(out, "omitted") || stderr != "" {
		t.Errorf("no effect without --body or --grep: %q %q", out, stderr)
	}
}

func TestLimitCauseOnlyWhenTheBudgetDidNotStopFirst(t *testing.T) {
	root := project(t, map[string]string{"a.go": goSource(numberedNames(40)...)})
	out, stderr, _ := runBudget(t, 100, root, "--limit", "30")
	n := len(lines(out))
	if want := fmt.Sprintf("zazat: output cut at 100 bytes: definitions 1-%d of 40 shown; add --skip %d to continue, narrow with PATH, --kind or --name, or use --no-limit (fields need -k field)\n", n, n); stderr != want {
		t.Errorf("budget first: %q", stderr)
	}
	body := project(t, map[string]string{"a.go": "package p\nfunc A() {\n\ta()\n}\nfunc B() {\n\tb()\n}\nfunc C() {}\n"})
	whole := len("a.go:2-4  func A()\nfunc A() {\n\ta()\n}\n\na.go:5-7  func B()\n")
	_, stderr, _ = runBudget(t, whole, body, "--body", "--limit", "2")
	if want := fmt.Sprintf("zazat: --limit 2 and output cut at %d bytes: definitions 1-2 of 3 shown, 1 without full body; add --skip 1 to continue, narrow with PATH, --kind or --name, raise --limit, or use --no-limit (fields need -k field)\n", whole); stderr != want {
		t.Errorf("both: %q", stderr)
	}
}

func TestPartialBodyAfterDocstringMarker(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def f():\n    \"\"\"Summary.\n    detail\n    \"\"\"\n" + strings.Repeat("    pass\n", 30)})
	prefix := "1-34  def f()\n1\tdef f():\n2\t    \"\"\"Summary.\n\t    ... docstring lines 3-4 omitted (--doc)\n"
	marker := "\t... lines 5-34 omitted (--no-limit)\n"
	out, stderr, _ := runBudget(t, len(prefix+marker), root, "a.py", "--numbered-body")
	if out != prefix+marker || !strings.Contains(stderr, "definition 1 of 1 shown, 1 without full body") {
		t.Errorf("%q %q", out, stderr)
	}
}

func TestSinksWriteBeforeFinishWithoutBudget(t *testing.T) {
	d := &definition.Definition{Kind: "function", Name: "A", Path: "a.go", Signature: "func A()", Language: "go", StartLine: 1, EndLine: 1, DocStartLine: 1}
	for _, tc := range []struct {
		name string
		cfg  config
	}{
		{"listing", config{opts: &options{}}},
		{"body", config{opts: &options{body: true}}},
		{"json", config{opts: &options{}, jsonOutput: true}},
		{"grep", config{opts: &options{grep: regexp.MustCompile("A")}}},
		{"grep json", config{opts: &options{grep: regexp.MustCompile("A")}, jsonOutput: true}},
	} {
		var out strings.Builder
		s := newSink(&out, tc.cfg)
		s.write([]result{{d, []match{{1, "func A() {}"}}}}, []byte("func A() {}\n"))
		if out.Len() == 0 {
			t.Errorf("%s: nothing written before finish", tc.name)
		}
	}
	var out strings.Builder
	s := newSink(&out, config{opts: &options{grep: regexp.MustCompile("A")}, budget: outputBudget})
	s.write([]result{{d, []match{{1, "func A() {}"}}}}, nil)
	if out.Len() != 0 {
		t.Error("a limited --grep writes before finish")
	}
	s.finish()
	if out.Len() == 0 {
		t.Error("finish wrote nothing")
	}
}
