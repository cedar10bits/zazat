package jsts

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/extract/extracttest"
)

func extractorFor(t *testing.T, path string) *Extractor {
	t.Helper()
	newFn := NewJavaScript
	switch filepath.Ext(path) {
	case ".ts", ".mts", ".cts":
		newFn = NewTypeScript
	case ".tsx":
		newFn = NewTSX
	}
	e := newFn()
	t.Cleanup(e.Close)
	return e
}

func TestGolden(t *testing.T) {
	for _, pattern := range []string{"testdata/*.js", "testdata/*.jsx", "testdata/*.ts", "testdata/*.tsx", "testdata/modern/js/*.mjs", "testdata/modern/js/*.js", "testdata/modern/ts/*.ts"} {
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

func TestJSSyntaxDiagnosticsAreIgnored(t *testing.T) {
	defs, err := NewJavaScript().Extract("a.js", []byte("export function f(x: number): number { return x; }"))
	if err != nil || len(defs) != 1 || defs[0].Signature != "function f(x: number): number" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestJSDocDoesNotChangeDefinitions(t *testing.T) {
	src := `/** @typedef {number} Alias */
const a = 1;
/** @callback Handler
 * @param {Alias} x
 * @returns {Alias}
 */
/** @satisfies {number} */
const b = 2;
/** @type {(x: number) => number} */
const fn = x => x;
/** @template T
 * @param {T} x
 * @returns {T}
 */
function identity(x) { return x; }
/** @overload
 * @param {string} x
 * @returns {string}
 */
/** @param {string} x */
function overloaded(x) { return x; }
class A {
  /** @private */
  method() {}
}
`
	before, err := NewJavaScript().Extract("a.js", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var plain strings.Builder
	for _, line := range strings.SplitAfter(src, "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "/**") || strings.HasPrefix(trimmed, "*") {
			plain.WriteByte('\n')
		} else {
			plain.WriteString(line)
		}
	}
	after, err := NewJavaScript().Extract("a.js", []byte(plain.String()))
	for i := range before {
		before[i].DocStartLine = before[i].StartLine
	}
	if err != nil || len(after) != 7 || !reflect.DeepEqual(before, after) {
		t.Fatalf("with docs=%+v\nwithout docs=%+v\nerr=%v", before, after, err)
	}
}

func TestBOMShebangCRLFAndUnicode(t *testing.T) {
	for path, src := range map[string]string{
		"bom.ts":        "\uFEFF\r\n// docs\r\nconst 日本語 = 1;\r\n",
		"script.js":     "#!/usr/bin/env node\r\n// docs\r\nconst 日本語 = 1;\r\n",
		"bom-script.js": "\uFEFF#!/x\n// docs\nconst 日本語 = 1;\n",
		"bom-script.ts": "\uFEFF#!/x\n// docs\nconst 日本語 = 1;\n",
	} {
		defs, err := extractorFor(t, path).Extract(path, []byte(src))
		if err != nil || len(defs) != 1 || defs[0].Name != "日本語" ||
			defs[0].StartLine != 3 || defs[0].EndLine != 3 || defs[0].DocStartLine != 2 {
			t.Errorf("%s: defs=%+v err=%v", path, defs, err)
		}
	}
}

func TestAnonymousDefaultAndMissingClassNames(t *testing.T) {
	for _, src := range []string{
		"export default function() { const local = 1; }",
		"export default class { member() {} }",
		"class { member() {} }",
	} {
		defs, _ := NewTypeScript().Extract("a.ts", []byte(src))
		if len(defs) != 0 {
			t.Errorf("%s: defs=%+v", src, defs)
		}
	}
}

func TestEmptyMultilineBindingInSignature(t *testing.T) {
	src := "const fn = ({\r\n}) => 1;\r\n"
	defs, err := NewTypeScript().Extract("a.ts", []byte(src))
	if err != nil || len(defs) != 1 || defs[0].Signature != "const fn = ({ }) =>" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestParserPanicReturnsParseError(t *testing.T) {
	var ex Extractor
	defs, err := ex.Extract("a.ts", []byte("const a = 1;"))
	if len(defs) != 0 || err == nil || errors.Is(err, definition.ErrSyntax) ||
		!strings.HasPrefix(err.Error(), "parse failed:") {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestBOMBeforeFirstLineDocComment(t *testing.T) {
	src := "\uFEFF// docs\r\nexport const 日本語 = 1;\r\n"
	defs, err := NewTypeScript().Extract("a.ts", []byte(src))
	if err != nil || len(defs) != 1 || defs[0].Signature != "const 日本語 = 1" ||
		defs[0].StartLine != 2 || defs[0].EndLine != 2 || defs[0].DocStartLine != 1 {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestJSXTextInSignature(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"hi there", "hi there"},
		{"  hi there  ", "  hi there  "},
		{"  hi there", "  hi there"},
		{"hi there  ", "hi there  "},
		{"// x", "// x"},
		{"/* x */", "/* x */"},
		{"   ", "   "},
		{"<b/>  tail  <c/>", "<b/>  tail  <c/>"},
		{"\n  hello\n", "…"},
		{"\n  <b/>\n", " <b/> "},
	} {
		src := "function f(x = <a>" + tc.text + "</a>) {}"
		want := "function f(x = <a>" + tc.want + "</a>)"
		defs, err := NewJavaScript().Extract("a.jsx", []byte(src))
		if err != nil || len(defs) != 1 || defs[0].Signature != want {
			t.Errorf("text=%q: defs=%+v err=%v", tc.text, defs, err)
		}
	}
}

func TestLegacyScriptDiagnostics(t *testing.T) {
	const fn = "function f() {}\n"
	for _, tc := range []struct{ name, legacy, clean string }{
		{"octal", "var x = 010;\n", "var x = 8;\n"},
		{"octal escape", "var x = \"\\07\";\n", "var x = \"\\x07\";\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, ext := range []string{".js", ".cjs", ".mjs", ".ts", ".jsx"} {
				path := "a" + ext
				ex := extractorFor(t, path)
				defs, err := ex.Extract(path, []byte(tc.legacy+fn))
				if ext == ".js" || ext == ".cjs" {
					want, cleanErr := ex.Extract(path, []byte(tc.clean+fn))
					if cleanErr != nil || err != nil || !reflect.DeepEqual(defs, want) {
						t.Errorf("%s: defs=%+v err=%v, want defs=%+v err=%v", path, defs, err, want, cleanErr)
					}
				} else if !errors.Is(err, definition.ErrSyntax) {
					t.Errorf("%s: err=%v, want ErrSyntax", path, err)
				}
			}
		})
	}
}

func TestLegacyScriptDiagnosticsKeepOtherErrors(t *testing.T) {
	for _, src := range []string{
		"var x = 010;\nconst broken = ;\n",
		"<!-- comment here\nfunction f() {}\n",
		"  --> comment here\nfunction f() {}\n",
		"<!-- comment here\nconst broken = ;\n",
		"--> comment here\nconst broken 1;\n",
		"const broken = 1 --> stray text;\n",
		"<!-- comment here\rconst broken 1;\r",
	} {
		for _, path := range []string{"a.js", "a.cjs"} {
			if _, err := NewJavaScript().Extract(path, []byte(src)); !errors.Is(err, definition.ErrSyntax) {
				t.Errorf("%s: src=%q err=%v, want ErrSyntax", path, src, err)
			}
		}
	}
}
