package python

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/definition/definitiontest"
)

func TestGolden(t *testing.T) {
	e := New()
	definitiontest.Run(t, "testdata/*.py", func(string) definition.Extractor { return e })
	definitiontest.Run(t, "testdata/*.pyi", func(string) definition.Extractor { return e })
}

func TestNamedEscapeRemainsLiteral(t *testing.T) {
	const src = `X = f"\N{EM DASH}"`
	defs, err := New().Extract("escape.py", []byte(src))
	if err != nil || len(defs) != 1 || defs[0].Signature != src {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestSyntaxError(t *testing.T) {
	e := New()
	defs, err := e.Extract("a.py", []byte("def before():\n    pass\n\ndef broken(:\n    pass\n"))
	if !errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("err = %v, want ErrSyntax", err)
	}
	found := false
	for _, d := range defs {
		if d.Name == "before" && d.StartLine == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("before not recovered: %+v", defs)
	}
}

func TestInstanceAttributeSyntaxRecovery(t *testing.T) {
	const fixture = "testdata/recovery/instance_attrs"
	src, err := os.ReadFile(fixture + ".py")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(fixture + ".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defs, err := New().Extract("instance_attrs.py", src)
	if !errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("err = %v, want ErrSyntax", err)
	}
	definitiontest.Compare(t, definitiontest.Serialize(t, defs), string(want))
}

func TestAllWithoutAssignmentStartsEmpty(t *testing.T) {
	e := New()
	defs, err := e.Extract("a.py", []byte("__all__ += [\"a\"]\ndef a(): pass\ndef b(): pass\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, d := range defs {
		got[d.Name] = d.Exported
	}
	if !got["a"] || got["b"] {
		t.Errorf("exported = %v", got)
	}
}

func TestAllInvalidElementFallsBackToNames(t *testing.T) {
	for _, value := range []string{`["public", dynamic]`, `[f"{dynamic}"]`} {
		defs, err := New().Extract("a.py", []byte("__all__ = "+value+"\ndef public(): pass\ndef _private(): pass\n"))
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, d := range defs {
			got[d.Name] = d.Exported
		}
		if !got["public"] || got["_private"] {
			t.Errorf("%s: exported=%v", value, got)
		}
	}
}

func TestClassWithMissingBody(t *testing.T) {
	defs, err := New().Extract("a.py", []byte("class Missing:\ndef after(): pass\n"))
	if !errors.Is(err, definition.ErrSyntax) || len(defs) != 2 || defs[0].Name != "Missing" || defs[1].Name != "after" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestAllReassignmentResets(t *testing.T) {
	e := New()
	src := "__all__ = [\"a\"]\n__all__ += [\"b\"]\n__all__ = [\"c\"]\ndef a(): pass\ndef b(): pass\ndef c(): pass\n"
	defs, err := e.Extract("a.py", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, d := range defs {
		got[d.Name] = d.Exported
	}
	if got["a"] || got["b"] || !got["c"] {
		t.Errorf("exported = %v", got)
	}
}

func TestMultiLineDefaultStaysOnOneLine(t *testing.T) {
	e := New()
	defs, err := e.Extract("a.py", []byte("def f(x=\"\"\"a\nb\"\"\"):\n    pass\n"))
	if err != nil || len(defs) != 1 || defs[0].Signature != "def f(x=…)" {
		t.Errorf("defs=%+v err=%v", defs, err)
	}
}

func TestExtractionDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		src string
		bad bool
	}{
		{"x = 1 +\n", false},
		{"print \"x\"\n", false},
		{"x = lambda p=1: p\n", false},
		{"x = 'unterminated\n", true},
		{"x = f\"}\"\n", true},
		{"x = `\n", true},
		{"x = (1]\n", true},
		{"x = [\n", true},
		{"  x = 1\n", true},
		{"if ok:\n    x = 1\n  y = 2\n", true},
		{"def f():\n", true},
		{"def f()\n", true},
		{"class C extra: pass\n", true},
		{"type X[T]\n", true},
		{"@wrapped\nx = 1\n", true},
		{"call() = 1\n", true},
		{"*x = 1\n", true},
		{"*x, *y = 1, 2\n", true},
		{"a, b: int = 1, 2\n", true},
		{"x = = 1\n", true},
		{"x =\n", true},
	} {
		t.Run(tt.src, func(t *testing.T) {
			_, err := New().Extract("test.py", []byte(tt.src))
			if tt.bad && !errors.Is(err, definition.ErrSyntax) || !tt.bad && err != nil {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestReuseAndSameLineOrdering(t *testing.T) {
	e := New()
	if _, err := e.Extract("bad.py", []byte("c = [")); !errors.Is(err, definition.ErrSyntax) {
		t.Fatal(err)
	}
	defs, err := e.Extract("ok.py", []byte("z, a = 1, 2; b = 3\n"))
	var names []string
	for _, d := range defs {
		names = append(names, d.Name)
	}
	if err != nil || !reflect.DeepEqual(names, []string{"z", "a", "b"}) {
		t.Fatalf("names=%v err=%v", names, err)
	}
}

func TestIdentifierDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		src   string
		names []string
	}{
		{"€ = 2", nil},
		{"x€ = 3", nil},
		{"x\xff = 4", nil},
		{"変数 = 1; é = 2; e\u0301 = 3", []string{"変数", "é", "e\u0301"}},
	} {
		t.Run(tt.src, func(t *testing.T) {
			defs, err := New().Extract("identifiers.py", []byte(tt.src))
			var names []string
			for _, d := range defs {
				names = append(names, d.Name)
			}
			if !reflect.DeepEqual(names, tt.names) || tt.names == nil && !errors.Is(err, definition.ErrSyntax) || tt.names != nil && err != nil {
				t.Fatalf("names=%q err=%v, want names=%q", names, err, tt.names)
			}
		})
	}
}

func TestTripleQuoteRecovery(t *testing.T) {
	for _, tt := range []struct {
		name string
		src  string
		want []string
	}{
		{"plain", "Y = \"\"\"unterminated\ndef after(): pass\n", []string{"Y", "after"}},
		{"class", "class C:\n    x = 1\n    Y = \"\"\"unterminated\n    def method(self): pass\ndef after(): pass\n", []string{"C", "C.x", "C.Y", "C.method", "after"}},
		{"raw in function", "def outer():\n    Y = r\"\"\"unterminated\n    def local(): pass\ndef after(): pass\n", []string{"outer", "after"}},
		{"docstring", "def outer():\r\n    \"\"\"unterminated\r\n    Details.\r\n@decorator\r\nasync def after(): pass\r\n", []string{"outer", "after"}},
		{"bytes in brackets", "Y = [b\"\"\"unterminated\nclass After: pass\n", []string{"Y", "After"}},
		{"f-string", "Y = f\"\"\"unterminated\ndef after(): pass\n", []string{"Y", "after"}},
		{"failed field", "Y = f\"\"\"unterminated {value:\ndef after(): pass\n", []string{"Y", "after"}},
		{"t-string", "Y = t\"\"\"unterminated {value}\ndef after(): pass\n", []string{"Y", "after"}},
		{"next assignment", "Y = \"\"\"unterminated\nZ: int = 1\n", []string{"Y", "Z"}},
		{"apparent close in next assignment", "Y = \"\"\"unterminated\ndef after(): pass\nZ = \"\"\"stray\ndef final(): pass\n", []string{"Y", "after", "Z", "final"}},
		{"stray delimiter after failed field", "Y = f\"\"\"unterminated {value:\ndef after(): pass\n\"\"\"\nZ = 1\n", []string{"Y", "after", "Z"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defs, err := New().Extract("recovery.py", []byte(tt.src))
			var got []string
			for _, d := range defs {
				got = append(got, d.QualifiedName())
			}
			if !errors.Is(err, definition.ErrSyntax) || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("definitions=%q err=%v, want definitions=%q and ErrSyntax", got, err, tt.want)
			}
		})
	}
}

func TestTripleQuoteRecoveryInBrackets(t *testing.T) {
	type span struct {
		name       string
		start, end int
	}
	for _, tt := range []struct {
		name string
		src  string
		want []span
	}{
		{"call argument", "X = foo(\"\"\"a,\n    b)\nY = 2", []span{{"X", 1, 2}, {"Y", 3, 3}}},
		{"list element", "X = [1,\n  \"\"\"a\n]\nY = 2\ndef f(): pass", []span{{"X", 1, 3}, {"Y", 4, 4}, {"f", 5, 5}}},
		{"default value", "def f(a=\"\"\":\n    pass\ndef g(): pass", []span{{"f", 1, 2}, {"g", 3, 3}}},
		{"decorator", "@dec(\"\"\"x)\ndef f(): pass", []span{{"f", 1, 2}}},
		{"base class and suite", "class C(Base[\"\"\":\n    x = 1\nclass D: pass", []span{{"C", 1, 2}, {"C.x", 2, 2}, {"D", 3, 3}}},
		{"suite at EOF", "def f(a=f\"\"\"{x:\n    pass\n", []span{{"f", 1, 2}}},
		{"comment before suite", "def f(a=\"\"\":\n    # note\n    pass\ndef g(): pass\n", []span{{"f", 1, 3}, {"g", 4, 4}}},
		{"unindented continuation", "def f(a=\"\"\":\ntext\ndef g(): pass\n", []span{{"f", 1, 2}, {"g", 3, 3}}},
		{"comment at EOF", "def f(a=\"\"\":\n# note", []span{{"f", 1, 2}}},
		{"spaces at EOF", "def f(a=\"\"\":\n   ", []span{{"f", 1, 2}}},
		{"no newline", "def f(a=\"\"\"", []span{{"f", 1, 1}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defs, err := New().Extract("recovery.py", []byte(tt.src))
			var got []span
			for _, d := range defs {
				got = append(got, span{d.QualifiedName(), d.StartLine, d.EndLine})
			}
			if !errors.Is(err, definition.ErrSyntax) || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("definitions=%+v err=%v, want definitions=%+v and ErrSyntax", got, err, tt.want)
			}
		})
	}
}

func TestClosedTripleQuoteContainingCode(t *testing.T) {
	for _, expr := range []string{"%s", "%s r\"tail\"", "%s if cond else other", "%s in other", "[%s for x in other]"} {
		src := "Y = " + strings.Replace(expr, "%s", "\"\"\"example\ndef hidden(): pass\n\"\"\"", 1) + "\ndef after(): pass\n"
		defs, err := New().Extract("example.py", []byte(src))
		if err != nil || len(defs) != 2 || defs[0].Name != "Y" || defs[0].EndLine != 3 || defs[1].Name != "after" {
			t.Errorf("expression=%q definitions=%+v err=%v", expr, defs, err)
		}
	}
}

func TestDocComments(t *testing.T) {
	src := "# a1\n# a2\ndef a(): pass\n\n# detached\n\ndef b(): pass\nx = 1  # trailing\ndef c(): pass\ndef d():\n    pass\n    # deeper\ndef e(): pass\nclass K:\n    # m doc\n    def m(self): pass\n"
	defs, err := New().Extract("docs.py", []byte(src))
	var got [][3]int
	for _, d := range defs {
		got = append(got, [3]int{d.DocStartLine, d.StartLine, d.EndLine})
	}
	want := [][3]int{{1, 3, 3}, {7, 7, 7}, {8, 8, 8}, {9, 9, 9}, {10, 10, 12}, {13, 13, 13}, {14, 14, 16}, {15, 16, 16}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ranges=%v err=%v", got, err)
	}
}

func TestCRLFDocstringsInNestedScopes(t *testing.T) {
	src := "class C:\r\n\tdef method(self):\r\n\t\tdef local():\r\n\t\t\t\"\"\"Summary.\r\n\t\t\tMore.\r\n\t\t\t\"\"\"\r\n\t\t\tself.skip = 1\r\n\f\t\tself.keep = 1\r\n"
	defs, err := New().Extract("docs.py", []byte(src))
	if err != nil || len(defs) != 3 || defs[2].Name != "keep" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
	for _, d := range defs[:2] {
		if !reflect.DeepEqual(d.Docstrings, []definition.LineRange{{Start: 5, End: 6}}) {
			t.Errorf("%s docstrings=%v", d.Name, d.Docstrings)
		}
	}
}

func FuzzExtract(f *testing.F) {
	for _, src := range []string{"def f():\n    \"\"\"Summary.\n    Detail.\n    \"\"\"\n", "class C:\n    def m(self): self.x = 1", "# doc\nX = [\n    1,\n]\n", "class C:\n    X = t\"\"\"{value\n    def method(self): pass\n"} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		defs, err := New().Extract("fuzz.py", []byte(src))
		if err != nil && !errors.Is(err, definition.ErrSyntax) {
			t.Fatal(err)
		}
		lines := strings.Count(src, "\n") + 1
		previous := 0
		for _, d := range defs {
			if d.DocStartLine < 1 || d.DocStartLine > d.StartLine || d.StartLine > d.EndLine || d.EndLine > lines || previous > d.StartLine || strings.ContainsAny(d.Signature, "\r\n") {
				t.Fatalf("bad definition %+v", d)
			}
			previous = d.StartLine
			end := d.StartLine
			for _, r := range d.Docstrings {
				if r.Start <= end || r.Start > r.End || r.End > d.EndLine {
					t.Fatalf("bad docstrings in %+v", d)
				}
				end = r.End
			}
		}
	})
}

func TestRetained(t *testing.T) {
	definitiontest.Retained(t, "testdata/*.py", New())
	definitiontest.Retained(t, "testdata/*.pyi", New())
}

func TestExtractorReuseAfterSyntaxError(t *testing.T) {
	x := New()
	if _, err := x.Extract("broken.py", []byte("def before():\n    pass\n\ndef broken(:\n    pass\n")); !errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("broken extract: err=%v", err)
	}
	src := []byte("def second():\n    \"\"\"doc\"\"\"\n    pass\n")
	got, err := x.Extract("next.py", src)
	want, wantErr := New().Extract("next.py", src)
	if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) || len(got) != 1 || got[0].Name != "second" {
		t.Fatalf("reused extract: defs=%+v, err=%v; fresh: defs=%+v, err=%v", got, err, want, wantErr)
	}
}

func TestExtractorReuseAfterLargeFile(t *testing.T) {
	x := New()
	large := []byte(strings.Repeat("# padding\n", 1<<17) + "__all__ = ['first']\ndef first(): pass\n")
	defs, err := x.Extract("large.py", large)
	if err != nil || len(defs) != 2 || defs[1].Name != "first" {
		t.Fatalf("large extract: defs=%+v, err=%v", defs, err)
	}
	if cap(x.source.entries) != 0 || cap(x.source.tokens) != 0 {
		t.Fatal("large extract retained render scratch")
	}
	small := []byte("def second():\n    \"\"\"doc\"\"\"\n    pass\n")
	got, err := x.Extract("small.py", small)
	want, wantErr := New().Extract("small.py", small)
	if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("reused extract: defs=%+v, err=%v; fresh: defs=%+v, err=%v", got, err, want, wantErr)
	}
}
