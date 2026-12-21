package jsts

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/definition/definitiontest"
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
	return newFn()
}

var fixturePatterns = []string{"testdata/*.js", "testdata/*.jsx", "testdata/*.ts", "testdata/*.tsx", "testdata/modern/js/*.mjs", "testdata/modern/js/*.js", "testdata/modern/ts/*.ts"}

func TestGolden(t *testing.T) {
	for _, pattern := range fixturePatterns {
		definitiontest.Run(t, pattern, func(path string) definition.Extractor { return extractorFor(t, path) })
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

func TestConstructorWithAccessibilityModifier(t *testing.T) {
	src := "class A {\n  private constructor(public value: number) {}\n}\n"
	defs, err := extractorFor(t, "a.ts").Extract("a.ts", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range defs {
		if d.Name == "value" {
			if d.Signature != "public value: number" {
				t.Errorf("value = %+v", d)
			}
			return
		}
	}
	t.Fatalf("value not found: %+v", defs)
}

func TestUnterminatedTemplateEndingAtNewline(t *testing.T) {
	defs, err := extractorFor(t, "a.ts").Extract("a.ts", []byte("const value = `unterminated\n"))
	if !errors.Is(err, definition.ErrSyntax) || len(defs) != 1 || defs[0].Name != "value" || defs[0].EndLine != 1 {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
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
  /** @readonly */
  callback = () => 1;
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
	if err != nil || len(after) != 8 || !reflect.DeepEqual(before, after) {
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
	ex := NewTypeScript()
	if _, err := ex.Extract("before.ts", []byte("export const before = 1;")); err != nil {
		t.Fatal(err)
	}
	scanner := ex.scanner
	ex.scanner = nil
	defs, err := ex.Extract("a.ts", []byte("const a = 1;"))
	if len(defs) != 0 || err == nil || errors.Is(err, definition.ErrSyntax) ||
		!strings.HasPrefix(err.Error(), "parse failed:") {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
	ex.scanner = scanner
	src := []byte("const after = 2;")
	got, err := ex.Extract("after.ts", src)
	want, wantErr := NewTypeScript().Extract("after.ts", src)
	if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) || len(got) != 1 || got[0].Name != "after" {
		t.Fatalf("reused extract after panic: defs=%+v, err=%v; fresh: defs=%+v, err=%v", got, err, want, wantErr)
	}
}

func TestExtractorReuseAfterSyntaxError(t *testing.T) {
	for _, path := range []string{"broken.ts", "broken.js"} {
		t.Run(path, func(t *testing.T) {
			ex := extractorFor(t, path)
			if _, err := ex.Extract(path, []byte("export const before = 1;\nexport function broken( {\n")); !errors.Is(err, definition.ErrSyntax) {
				t.Fatalf("broken extract: err=%v", err)
			}
			src := []byte("export function second(value) { return value; }\n")
			got, err := ex.Extract("next"+filepath.Ext(path), src)
			want, wantErr := extractorFor(t, path).Extract("next"+filepath.Ext(path), src)
			if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) || len(got) != 1 || got[0].Name != "second" {
				t.Fatalf("reused extract: defs=%+v, err=%v; fresh: defs=%+v, err=%v", got, err, want, wantErr)
			}
		})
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

func TestRetained(t *testing.T) {
	for _, pattern := range fixturePatterns {
		definitiontest.Retained(t, pattern, extractorFor(t, pattern))
	}
}

func TestExtractorReuseAfterLargeFile(t *testing.T) {
	ex := NewTypeScript()
	large := []byte(strings.Repeat("// padding\n", definition.ScratchSourceLimit/10) + "export const first = 1;\n")
	defs, err := ex.Extract("large.ts", large)
	if err != nil || len(defs) != 1 || defs[0].Name != "first" {
		t.Fatalf("large extract: defs=%+v, err=%v", defs, err)
	}
	if cap(ex.source.lines) != 0 || cap(ex.source.entries) != 0 || cap(ex.source.tokens) != 0 {
		t.Fatal("large extract retained scratch")
	}
	small := []byte("export function second() {}\n")
	got, err := ex.Extract("small.ts", small)
	want, wantErr := NewTypeScript().Extract("small.ts", small)
	if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("reused extract: defs=%+v, err=%v; fresh: defs=%+v, err=%v", got, err, want, wantErr)
	}
}

func TestCommonJSAssignments(t *testing.T) {
	cases := []struct {
		src  string
		want []string
	}{
		{"exports.a = exports.b = () => 1", []string{"a", "b"}},
		{"exports.a = exports.b = void 0; exports.__esModule = true", nil},
		{"function top(){}; module.exports = exports = top", []string{"top"}},
		{"exports.Color = Color = {}; var Color", []string{"Color"}},
		{"var p = module.exports = function(){}; var q = exports.q = () => 1", []string{"p", "q"}},
		{"var api = module.exports = { one(){}, two: 2 }", []string{"api", "one", "two"}},
		{"let api = exports = module.exports = { one(){}, two: 2 }", []string{"api", "one", "two"}},
		{"const api = module.exports = module.exports = { one(){}, two: 2 }", []string{"api", "one", "two"}},
		{"var api = module.exports = { top, b: ident, c: 3 }; function top(){}; function ident(){}", []string{"api", "c", "top", "ident"}},
		{"var api = exports.x = { one(){}, two: 2 }", []string{"api"}},
		{"const p = module.exports = function named(){}; let q = exports.q = () => 1", []string{"p", "q"}},
		{"exports['x'] = function(){}; Object.defineProperty(exports, 'x', {get(){}})", nil},
		{"function x(){}; exports['alias'] = x", []string{"x"}},
		{"function x(){}; module.exports = { \"alias\": x, \"hidden\": () => 1 }", []string{"x"}},
		{"exports._ = class { method() {} }; exports.visible = 1", []string{"visible"}},
		{"exports.default = (function(){}); exports.conditional = c ? f : g", []string{"default", "conditional"}},
		{"module.exports = class { method() {} }", nil},
		{"module.exports = { ['x']: 1, 'y': 2, ...other }", nil},
		{"Foo.bar = Foo.bar || function(){}; config.debug = true; this.x = 1; Foo.x += 1", nil},
		{"Foo.prototype.x = 1; window.onload = function(){}; ns.Foo.bar = class { run(){} }", []string{"Foo.x", "window.onload", "ns.Foo.bar", "ns.Foo.bar.run"}},
		{"if (ready) exports.a = () => 1; exports.b = 2, exports.c = 3; (() => { exports.hidden = 1 })()", []string{"a", "b", "c"}},
		{"exports.a = 1; exports.a = 2", []string{"a", "a"}},
		{"module.exports = { alias: top }; function top() {}", []string{"top"}},
		{"exports.x = /** @type {Function} */ (function() {})", []string{"x"}},
		{"Foo['bar'] = function(){}", nil},
		{"Foo.prototype = { bar }", []string{"Foo.bar"}},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			defs, err := NewJavaScript().Extract("a.js", []byte(c.src))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, d := range defs {
				got = append(got, d.QualifiedName())
				if !d.Exported {
					t.Errorf("not exported: %+v", d)
				}
				for _, part := range strings.Split(d.QualifiedName(), ".") {
					if !strings.Contains(c.src, part) {
						t.Errorf("name part %q absent from source", part)
					}
				}
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestCommonJSVisibility(t *testing.T) {
	src := "function x(){}; exports.x = function(){}; function y(){}; exports.alias = y"
	defs, err := NewJavaScript().Extract("a.js", []byte(src))
	if err != nil || len(defs) != 3 || defs[0].Exported || !defs[1].Exported || !defs[2].Exported {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
	for _, path := range []string{"a.ts", "a.cts"} {
		defs, err := extractorFor(t, path).Extract(path, []byte("function top(){}; module.exports = top; exports.x = () => 1; Foo.bar = () => 1; Foo.prototype.x = 1"))
		if err != nil || len(defs) != 1 || defs[0].Exported {
			t.Errorf("%s: defs=%+v err=%v", path, defs, err)
		}
	}
}

func TestCommonJSGlobalValues(t *testing.T) {
	src := "var undefined, NaN, Infinity; exports.u = undefined; module.exports.n = NaN; module.exports = { i: Infinity }"
	defs, err := NewJavaScript().Extract("a.js", []byte(src))
	if err != nil || len(defs) != 6 {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
	for i, name := range []string{"undefined", "NaN", "Infinity", "u", "n", "i"} {
		d := defs[i]
		if d.Name != name || d.Kind != definition.Variable || d.Exported != (i >= 3) {
			t.Errorf("unexpected definition: %+v", d)
		}
	}
}

func TestCommonJSMissingContainerName(t *testing.T) {
	defs, err := NewJavaScript().Extract("a.js", []byte("Foo..bar = function(){}"))
	if !errors.Is(err, definition.ErrSyntax) || len(defs) != 0 {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestCommonJSVariableObjectKinds(t *testing.T) {
	for _, keyword := range []string{"var", "let", "const"} {
		src := keyword + " api = module.exports = { one(){}, two: 2 }"
		for _, path := range []string{"a.js", "a.ts", "a.cts"} {
			defs, err := extractorFor(t, path).Extract(path, []byte(src))
			kind := definition.Variable
			if keyword == "const" {
				kind = definition.Constant
			}
			js := path == "a.js"
			wantCount := 1
			if js {
				wantCount = 3
			}
			if err != nil || len(defs) != wantCount {
				t.Fatalf("%s %s: defs=%+v err=%v", path, keyword, defs, err)
			}
			if d := defs[0]; d.Name != "api" || d.Kind != kind || d.Subkind != keyword || d.Exported != js {
				t.Errorf("%s %s: unexpected variable: %+v", path, keyword, d)
			}
			if js && (defs[1].Name != "one" || defs[1].Kind != definition.Function || !defs[1].Exported ||
				defs[2].Name != "two" || defs[2].Kind != definition.Variable || !defs[2].Exported) {
				t.Errorf("%s %s: unexpected members: %+v", path, keyword, defs[1:])
			}
		}
	}
}
