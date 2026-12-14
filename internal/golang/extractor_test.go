package golang

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/definition/definitiontest"
)

func TestGolden(t *testing.T) {
	e := New()
	definitiontest.Run(t, "testdata/*.go", func(string) definition.Extractor { return e })
}

func TestExtractorReuse(t *testing.T) {
	e := New()
	a, _ := e.Extract("a.go", []byte("package a\nfunc A() {}\n"))
	b, _ := e.Extract("b.go", []byte("package b\nfunc B() {}\nfunc C() {}\n"))
	if len(a) != 1 || a[0].Name != "A" || a[0].Path != "a.go" {
		t.Errorf("a = %+v", a)
	}
	if len(b) != 2 || b[0].Name != "B" || b[1].Name != "C" {
		t.Errorf("b = %+v", b)
	}
}

func TestExtractorReuseAfterSyntaxError(t *testing.T) {
	ex := New()
	if _, err := ex.Extract("broken.go", []byte("package broken\nfunc Before() {}\nfunc Broken(\n")); !errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("broken extract: err=%v", err)
	}
	src := []byte("package next\n// Second documents Second.\nfunc Second() {}\n")
	got, err := ex.Extract("next.go", src)
	want, wantErr := New().Extract("next.go", src)
	if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) || len(got) != 1 || got[0].Name != "Second" {
		t.Fatalf("reused extract: defs=%+v, err=%v; fresh: defs=%+v, err=%v", got, err, want, wantErr)
	}
}

func TestEndLineExcludesTrailingNewlineColumn(t *testing.T) {
	e := New()
	defs, err := e.Extract("a.go", []byte("package a\n\nfunc A() {\n}\n"))
	if err != nil || len(defs) != 1 {
		t.Fatalf("defs=%v err=%v", defs, err)
	}
	if defs[0].StartLine != 3 || defs[0].EndLine != 4 {
		t.Errorf("range = %d-%d, want 3-4", defs[0].StartLine, defs[0].EndLine)
	}
}

func TestDeclarationAndDocStarts(t *testing.T) {
	e := New()
	src := "package p\n// Config doc.\n//go:generate echo\ntype Config struct {\n\t// Name doc.\n\tName string\n}\n// Group doc.\nconst (\n\tA = 1\n)\n"
	defs, err := e.Extract("a.go", []byte(src))
	if err != nil || len(defs) != 3 {
		t.Fatalf("defs=%v err=%v", defs, err)
	}
	for i, want := range []struct {
		name       string
		start, doc int
	}{{"Config", 4, 2}, {"Name", 6, 5}, {"A", 10, 10}} {
		d := defs[i]
		if d.Name != want.name || d.StartLine != want.start || d.DocStartLine != want.doc {
			t.Errorf("definition %d = %+v, want %+v", i, d, want)
		}
	}
}

func TestSyntaxError(t *testing.T) {
	e := New()
	src := "package a\n\nfunc Before() {}\n\nfunc Broken( {\n\nfunc After() {}\n"
	defs, err := e.Extract("a.go", []byte(src))
	if !errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("err = %v, want ErrSyntax", err)
	}
	found := false
	for _, d := range defs {
		if d.Name == "Before" {
			found = true
		}
	}
	if !found {
		t.Errorf("Before not recovered: %+v", defs)
	}

	defs, err = e.Extract("b.go", []byte("package a\nfunc Ok() {}\n"))
	if err != nil || len(defs) != 1 {
		t.Errorf("clean file after error: defs=%v err=%v", defs, err)
	}
}

func TestEmptyFile(t *testing.T) {
	e := New()
	defs, err := e.Extract("a.go", nil)
	if err != nil || len(defs) != 0 {
		t.Errorf("defs=%v err=%v", defs, err)
	}
}

func TestContainerImplied(t *testing.T) {
	e := New()
	defs, err := e.Extract("a.go", []byte("package a\ntype S struct { Field int }\ntype I interface { Read() }\ntype T[K any] struct{}\nfunc (s *S) Run() {}\nfunc (s (S)) Paren() {}\nfunc (t T[K]) Generic() {}\nfunc Free() {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, d := range defs {
		found[d.Name] = true
		if d.ContainerImplied != (d.Name == "Run" || d.Name == "Paren" || d.Name == "Generic") {
			t.Errorf("%s: ContainerImplied = %v", d.Name, d.ContainerImplied)
		}
	}
	for _, name := range []string{"S", "Field", "I", "Read", "T", "Run", "Paren", "Generic", "Free"} {
		if !found[name] {
			t.Errorf("missing %s", name)
		}
	}
}

func TestMissingPackage(t *testing.T) {
	e := New()
	for _, tc := range []struct {
		src string
		err error
	}{
		{" \t\r\n", nil},
		{"\ufeff// comment\r\n/* more\r\n comments */\r\n", nil},
		{"//line other.go:100\n", nil},
		{"// comment\nfunc Before() {}", definition.ErrSyntax},
		{"/* unterminated", definition.ErrSyntax},
	} {
		defs, err := e.Extract("a.go", []byte(tc.src))
		if defs != nil || !errors.Is(err, tc.err) {
			t.Errorf("Extract(%q) = %v, %v, want nil, %v", tc.src, defs, err, tc.err)
		}
	}
}

func TestManySyntaxErrorsKeepEarlierDeclarations(t *testing.T) {
	src := "package a\nfunc Keep() {}\n" + strings.Repeat("func Broken() { var x = ; }\n", 15)
	defs, err := New().Extract("a.go", []byte(src))
	if !errors.Is(err, definition.ErrSyntax) || len(defs) == 0 || defs[0].Name != "Keep" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestPhysicalLinesAndCRLF(t *testing.T) {
	src := "\ufeffpackage a\r\n//line other.go:200\r\n\r\n/* Documentation\r\ncontinues here.\r\n*/\r\nfunc Keep() {\r\n}\r\n"
	defs, err := New().Extract("a.go", []byte(src))
	if err != nil || len(defs) != 1 {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
	d := defs[0]
	if d.Path != "a.go" || d.StartLine != 7 || d.EndLine != 8 || d.DocStartLine != 4 {
		t.Errorf("definition = %+v", d)
	}
}

func TestAdjacentAnonymousTypesAndTrailingComment(t *testing.T) {
	src := "package a\ntype T interface{ M() }; type S struct{} // trailing\ntype U struct{}\nfunc F[T interface{\n ~int\n}](x struct{\n V int\n}, y interface{\n M()\n}) {}\n"
	defs, err := New().Extract("a.go", []byte(src))
	if err != nil || len(defs) != 5 {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
	if defs[3].Name != "U" || defs[3].DocStartLine != 3 {
		t.Errorf("U = %+v", defs[3])
	}
	if want := "func F[T interface{…}](x struct{…}, y interface{…})"; defs[4].Signature != want {
		t.Errorf("signature = %q, want %q", defs[4].Signature, want)
	}
}

func TestTrailingCommentAtEOF(t *testing.T) {
	defs, err := New().Extract("a.go", []byte("package p\nfunc F() {}\n// trailing"))
	if err != nil || len(defs) != 1 || defs[0].Name != "F" || defs[0].EndLine != 2 {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestSingleLineAnonymousTypeInMultilineSignature(t *testing.T) {
	src := "package p\nfunc F(\n x struct{ X int },\n y interface{ M() },\n) {}\n"
	defs, err := New().Extract("a.go", []byte(src))
	if err != nil || len(defs) != 1 || defs[0].Signature != "func F(x struct{ X int }, y interface{ M() })" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestRawStringWithCarriageReturnInSignature(t *testing.T) {
	defs, err := New().Extract("a.go", []byte("package p\nfunc F(x [len(`a\rb`)]int) {}\n"))
	if err != nil || len(defs) != 1 || defs[0].Signature != "func F(x [len(…)]int)" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestUnterminatedRawStringInSignature(t *testing.T) {
	defs, err := New().Extract("a.go", []byte("package p\nfunc F(x [len(`unterminated"))
	if !errors.Is(err, definition.ErrSyntax) || len(defs) != 1 || defs[0].Name != "F" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestInvalidUTF8InSignature(t *testing.T) {
	src := "package a\nfunc Before() {}\nfunc Broken(x [\xff]int) {}\n"
	defs, err := New().Extract("a.go", []byte(src))
	if !errors.Is(err, definition.ErrSyntax) || len(defs) == 0 || defs[0].Name != "Before" {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
}

func TestUnclosedFunctionBody(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		end  int
	}{
		{"later declarations", " x := 1\n\nfunc B() {}\n\nfunc C() {}\n", 8},
		{"truncated body", " x := 1", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "package a\n\nfunc A() {\n" + tc.body
			defs, err := New().Extract("a.go", []byte(src))
			if !errors.Is(err, definition.ErrSyntax) || len(defs) != 1 {
				t.Fatalf("defs=%+v err=%v, want one recovered definition and ErrSyntax", defs, err)
			}
			d := defs[0]
			if d.Name != "A" || d.Signature != "func A()" || d.StartLine != 3 || d.EndLine != tc.end {
				t.Errorf("definition = %+v, want func A() on lines 3-%d", d, tc.end)
			}
		})
	}
}

func TestRetained(t *testing.T) {
	definitiontest.Retained(t, "testdata/*.go", New())
}

func TestExtractorReuseAfterLargeFile(t *testing.T) {
	ex := New()
	large := []byte("package p\n/*" + strings.Repeat("x", definition.ScratchSourceLimit) + "*/\nfunc First() {}\n")
	defs, err := ex.Extract("large.go", large)
	if err != nil || len(defs) != 1 || defs[0].Name != "First" {
		t.Fatalf("large extract: defs=%+v, err=%v", defs, err)
	}
	if cap(ex.comments) != 0 || cap(ex.entries) != 0 || cap(ex.tokens) != 0 || cap(ex.collapsed) != 0 {
		t.Fatal("large extract retained scratch")
	}
	small := []byte("package p\nfunc Second() {}\n")
	got, err := ex.Extract("small.go", small)
	want, wantErr := New().Extract("small.go", small)
	if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("reused extract: defs=%+v, err=%v; fresh: defs=%+v, err=%v", got, err, want, wantErr)
	}
}
