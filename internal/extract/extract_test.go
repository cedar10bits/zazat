package extract

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tspy "github.com/tree-sitter/tree-sitter-python/bindings/go"

	"github.com/cedar10bits/zazat/internal/definition"
)

type testHooks struct {
	f   *File
	aux []string
}

func (h *testHooks) Define(m *Match) []Def {
	if h.aux == nil {
		for _, n := range h.f.Aux("called") {
			h.aux = append(h.aux, h.f.Text(&n))
		}
	}
	sub := ""
	for _, w := range m.Wrappers {
		sub += w.Kind() + ">"
	}
	if c, ok := m.Captures["extra"]; ok {
		sub += "extra=" + h.f.Text(&c)
	}
	return []Def{{Name: m.Name, Kind: m.Kind, Subkind: sub, Signature: h.f.RenderNode(m.Node)}}
}

const baseQuery = `
(function_definition name: (identifier) @name) @definition.function
(class_definition name: (identifier) @name) @definition.type
(function_definition body: (block) @local)
(comment) @comment
`

func newTest(t *testing.T, query string) (*Extractor, *[]*testHooks) {
	t.Helper()
	var all []*testHooks
	spec := &Spec{
		Language: "python",
		Grammar:  tspy.Language(),
		Query:    query,
		Atoms:    []string{"string"},
		Skip:     []string{"comment"},
		Collapse: map[string]string{"dictionary": "{…}"},
		Brackets: "()[]",
		NewHooks: func(f *File) Hooks {
			h := &testHooks{f: f}
			all = append(all, h)
			return h
		},
	}
	e, err := New(spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e, &all
}

func extract(t *testing.T, query, src string) []definition.Definition {
	t.Helper()
	e, _ := newTest(t, query)
	defs, err := e.Extract("a.py", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return defs
}

func summary(defs []definition.Definition) string {
	var b strings.Builder
	for _, d := range defs {
		fmt.Fprintf(&b, "%d/%d-%d %s %s %s\n", d.DocStartLine, d.StartLine, d.EndLine, d.Kind, d.QualifiedName(), d.Subkind)
	}
	return b.String()
}

func expect(t *testing.T, defs []definition.Definition, want ...string) {
	t.Helper()
	got := summary(defs)
	w := strings.Join(want, "\n")
	if w != "" {
		w += "\n"
	}
	if got != w {
		t.Errorf("got:\n%swant:\n%s", got, w)
	}
}

func TestNewRejectsInvalidCaptures(t *testing.T) {
	for _, q := range []string{
		"(function_definition) @definition.heading",
		"(function_definition) @definition.class",
		"(function_definition) @definition",
		"(function_definition",
	} {
		_, err := New(&Spec{Language: "python", Grammar: tspy.Language(), Query: q})
		if err == nil {
			t.Errorf("%q accepted", q)
		}
	}
}

func TestEarlierPatternWins(t *testing.T) {
	q := `
(class_definition name: (identifier) @name (#eq? @name "Special")) @definition.constant
(class_definition name: (identifier) @name) @definition.type
`
	defs := extract(t, q, "class Special: pass\nclass Plain: pass\n")
	expect(t, defs, "1/1-1 constant Special ", "2/2-2 type Plain ")
}

func TestWrappersChainInnerToOuter(t *testing.T) {
	q := baseQuery + `
(decorated_definition definition: (_) @inner) @outer
(module (decorated_definition) @inner) @outer
`
	defs := extract(t, q, "x = 1\n@dec\ndef f(): pass\n")
	expect(t, defs, "1/1-3 function f decorated_definition>module>")
}

func TestLocalsAndContainers(t *testing.T) {
	src := `class Outer:
    def m(self):
        class Hidden:
            def h(self): pass
    class Inner:
        def n(self): pass
def top():
    def nested(): pass
class Tail: pass
`
	expect(t, extract(t, baseQuery, src),
		"1/1-6 type Outer ",
		"2/2-4 function Outer.m ",
		"5/5-6 type Outer.Inner ",
		"6/6-6 function Outer.Inner.n ",
		"7/7-8 function top ",
		"9/9-9 type Tail ",
	)
}

func TestDeadContainerHidesMembers(t *testing.T) {
	q := baseQuery + "(expression_statement (assignment left: (identifier) @name) @definition.field)\n"
	src := "class _:\n    a = 1\n    def m(self): pass\nclass Ok:\n    b = 2\n"
	expect(t, extract(t, q, src), "4/4-5 type Ok ", "5/5-5 field Ok.b ")
}

func TestDocComments(t *testing.T) {
	src := `# a1
# a2
def a(): pass

# detached

def b(): pass
x = 1  # trailing
def c(): pass
def d():
    pass
    # deeper
def e(): pass
class K:
    # m doc
    def m(self): pass
`
	expect(t, extract(t, baseQuery, src),
		"1/3-3 function a ",
		"7/7-7 function b ",
		"9/9-9 function c ",
		"10/10-12 function d ",
		"13/13-13 function e ",
		"14/14-16 type K ",
		"15/16-16 function K.m ",
	)
}

func TestLeadingSpansBlankLines(t *testing.T) {
	q := "(comment) @comment\n(decorator) @leading\n(function_definition name: (identifier) @name) @definition.function\n"
	expect(t, extract(t, q, "# doc\n@dec\n\ndef f(): pass\n"), "1/2-4 function f ")
	expect(t, extract(t, q, "# doc\n\n@dec\ndef f(): pass\n"), "3/3-4 function f ")
}

func TestCommentBetweenLeadingDecorators(t *testing.T) {
	q := baseQuery + "(decorator) @leading\n"
	src := "# doc\n@first\n# between\n@second\ndef f(): pass\ndef g(): pass\n"
	expect(t, extract(t, q, src), "1/2-5 function f ", "6/6-6 function g ")
}

func TestEndAtColumnZeroIsPreviousLine(t *testing.T) {
	defs := extract(t, "(module) @definition.variable @name\n", "x = 1\n")
	if len(defs) != 1 || defs[0].StartLine != 1 || defs[0].EndLine != 1 {
		t.Errorf("defs = %+v", defs)
	}
}

func TestUnderscoreAndMissingNamesDropped(t *testing.T) {
	q := "(expression_statement (assignment left: (identifier) @name) @definition.variable)\n"
	expect(t, extract(t, q, "_ = 1\nok = 2\n"), "2/2-2 variable ok ")
}

type reversedHooks struct{ f *File }

func (h *reversedHooks) Define(m *Match) []Def {
	var out []Def
	kids := h.f.Kids(m.Node)
	for _, kid := range slices.Backward(kids) {
		if n := kid.Node; n.Kind() == "identifier" {
			out = append(out, Def{Name: &n, Kind: m.Kind})
		}
	}
	return out
}

func TestSameLineOrderedByNamePosition(t *testing.T) {
	e, err := New(&Spec{
		Language: "python",
		Grammar:  tspy.Language(),
		Query:    "(expression_statement (assignment left: (pattern_list) @definition.variable))\n(comment) @comment\n",
		NewHooks: func(f *File) Hooks { return &reversedHooks{f: f} },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	defs, err := e.Extract("a.py", []byte("# doc\nc, a, b = 1, 2, 3\nz, y = 4, 5\n"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range defs {
		got = append(got, fmt.Sprintf("%d/%d:%s", d.DocStartLine, d.StartLine, d.Name))
	}
	if strings.Join(got, " ") != "1/2:c 1/2:a 1/2:b 3/3:z 3/3:y" {
		t.Errorf("order = %v", got)
	}
}

func TestMultiLineAtomBecomesEllipsis(t *testing.T) {
	defs := extract(t, baseQuery, "def f(x=\"\"\"a\nb\"\"\", y=\"c\"): pass\n")
	if want := `def f(x=…, y="c"): pass`; len(defs) != 1 || defs[0].Signature != want {
		t.Errorf("defs = %+v, want signature %q", defs, want)
	}
}

func TestSyntaxErrorKeepsRecoveredDefinitions(t *testing.T) {
	e, _ := newTest(t, baseQuery)
	defs, err := e.Extract("a.py", []byte("def ok(): pass\n\ndef broken(:\n"))
	if !errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("err = %v", err)
	}
	if len(defs) == 0 || defs[0].Name != "ok" {
		t.Errorf("defs = %+v", defs)
	}
}

func TestReuseAndManyMatches(t *testing.T) {
	e, _ := newTest(t, baseQuery)
	var b strings.Builder
	for i := range 500 {
		fmt.Fprintf(&b, "def f%d(): pass\n", i)
	}
	defs, err := e.Extract("a.py", []byte(b.String()))
	if err != nil || len(defs) != 500 {
		t.Fatalf("len=%d err=%v", len(defs), err)
	}
	for i, d := range defs {
		if want := fmt.Sprintf("f%d", i); d.Name != want || d.StartLine != i+1 || d.Signature != "def "+want+"(): pass" {
			t.Fatalf("defs[%d] = %+v", i, d)
		}
	}
	defs, err = e.Extract("b.py", []byte("def only(): pass\n"))
	if err != nil || len(defs) != 1 || defs[0].Path != "b.py" || defs[0].Language != "python" {
		t.Errorf("reuse: defs=%+v err=%v", defs, err)
	}
}

func TestCapturesAndAux(t *testing.T) {
	q := `
(expression_statement (assignment left: (identifier) @name right: (_) @extra) @definition.variable)
(module (expression_statement (call function: (identifier) @called)))
`
	e, all := newTest(t, q)
	defs, err := e.Extract("a.py", []byte("a = 1\nprint(a)\nlen(a)\n"))
	if err != nil {
		t.Fatal(err)
	}
	expect(t, defs, "1/1-1 variable a extra=1")
	if got := strings.Join((*all)[0].aux, ","); got != "print,len" {
		t.Errorf("aux = %v", got)
	}
}

func TestRender(t *testing.T) {
	q := "(function_definition name: (identifier) @name) @definition.function\n"
	src := "def f(\n    a,  # c\n    b: dict = {\n        1: 2,\n    },\n    s: str = \"x  y\",\n): pass\n"
	defs := extract(t, q, src)
	want := `def f(a, b: dict = {…}, s: str = "x  y"): pass`
	if len(defs) != 1 || defs[0].Signature != want {
		t.Errorf("signature = %q, want %q", defs[0].Signature, want)
	}
}
