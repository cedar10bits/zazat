package jsts

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/extract"
	"github.com/cedar10bits/zazat/internal/extract/extracttest"
)

func extractorFor(t *testing.T, path string) *extract.Extractor {
	t.Helper()
	newFn := NewJavaScript
	switch filepath.Ext(path) {
	case ".ts", ".mts", ".cts":
		newFn = NewTypeScript
	case ".tsx":
		newFn = NewTSX
	}
	e, err := newFn()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

func TestGolden(t *testing.T) {
	for _, pattern := range []string{"testdata/*.js", "testdata/*.jsx", "testdata/*.ts", "testdata/*.tsx"} {
		extracttest.Run(t, pattern, func(path string) definition.Extractor { return extractorFor(t, path) })
	}
}

func TestGrammarPerExtension(t *testing.T) {
	cases := []struct {
		path, src string
	}{
		{"a.ts", "const x = <T>y;\nexport function f() {}\n"},
		{"a.tsx", "export const C = () => <div />;\nexport function f() {}\n"},
	}
	for _, c := range cases {
		defs, err := extractorFor(t, c.path).Extract(c.path, []byte(c.src))
		if err != nil || len(defs) != 2 {
			t.Errorf("%s: defs=%+v err=%v", c.path, defs, err)
		}
	}
	if _, err := extractorFor(t, "a.ts").Extract("a.ts", []byte("const C = () => <div />;\n")); !errors.Is(err, definition.ErrSyntax) {
		t.Errorf("JSX in .ts: err = %v, want ErrSyntax", err)
	}
}

func TestSyntaxError(t *testing.T) {
	for _, path := range []string{"a.js", "a.ts"} {
		defs, err := extractorFor(t, path).Extract(path, []byte("function before() {}\n\nfunction broken( {\n"))
		if !errors.Is(err, definition.ErrSyntax) {
			t.Fatalf("%s: err = %v, want ErrSyntax", path, err)
		}
		if len(defs) == 0 || defs[0].Name != "before" || defs[0].StartLine != 1 {
			t.Errorf("%s: before not recovered: %+v", path, defs)
		}
	}
}

func TestLanguageNames(t *testing.T) {
	for path, want := range map[string]string{"a.js": "javascript", "a.ts": "typescript", "a.tsx": "typescript"} {
		defs, _ := extractorFor(t, path).Extract(path, []byte("function f() {}\n"))
		if len(defs) != 1 || defs[0].Language != want {
			t.Errorf("%s: %+v", path, defs)
		}
	}
}

func TestParameterPropertySignatureSkipsDecorators(t *testing.T) {
	src := "class A {\n  constructor(@Inject() private x: number) {}\n}\n"
	defs, err := extractorFor(t, "a.ts").Extract("a.ts", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range defs {
		if d.Name == "x" {
			if d.Signature != "private x: number" || d.Subkind != "parameter_property" {
				t.Errorf("x = %+v", d)
			}
			return
		}
	}
	t.Errorf("x not found: %+v", defs)
}

func TestMultiLineLiteralStaysOnOneLine(t *testing.T) {
	cases := map[string]string{
		"a.ts": "function f(x = `a\nb`): void {}\n",
		"a.js": "class A {\n  m(s = \"a\\\nb\") {}\n}\n",
	}
	want := map[string]string{"a.ts": "function f(x = …): void", "a.js": "m(s = …)"}
	for path, src := range cases {
		defs, err := extractorFor(t, path).Extract(path, []byte(src))
		if err != nil || len(defs) == 0 || defs[len(defs)-1].Signature != want[path] {
			t.Errorf("%s: defs=%+v err=%v", path, defs, err)
		}
	}
}

func TestMissingNameDropped(t *testing.T) {
	defs, err := extractorFor(t, "a.ts").Extract("a.ts", []byte("const { a: } = o;\nconst ok = 1;\n"))
	if !errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("err = %v", err)
	}
	if len(defs) != 1 || defs[0].Name != "ok" {
		t.Errorf("defs = %+v", defs)
	}
}

func TestExportClauseOnlyAtTopLevel(t *testing.T) {
	src := "function g() {}\nnamespace N {\n  function h() {}\n  export { g, h };\n}\n"
	defs, err := extractorFor(t, "a.ts").Extract("a.ts", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range defs {
		if d.Exported {
			t.Errorf("%s exported", d.Name)
		}
	}
	if len(defs) != 2 {
		t.Errorf("defs = %+v", defs)
	}
}

func TestTemplateLiteralTypes(t *testing.T) {
	for _, path := range []string{"a.ts", "a.tsx"} {
		src := "class C {\n field: `hello\nworld`;\n method(x: `a\nb`) {}\n single: `hello`;\n}\n"
		defs, err := extractorFor(t, path).Extract(path, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]definition.Definition{}
		for _, d := range defs {
			found[d.Name] = d
		}
		if found["field"].DeclaredType != "…" || found["method"].Signature != "method(x: …)" || found["single"].DeclaredType != "`hello`" {
			t.Errorf("%s: %+v", path, defs)
		}
	}
}
