package golang

import (
	"errors"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/extract"
	"github.com/cedar10bits/zazat/internal/extract/extracttest"
)

func newExtractor(t *testing.T) *extract.Extractor {
	t.Helper()
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

func TestGolden(t *testing.T) {
	e := newExtractor(t)
	extracttest.Run(t, "testdata/*.go", func(string) definition.Extractor { return e })
}

func TestExtractorReuse(t *testing.T) {
	e := newExtractor(t)
	a, _ := e.Extract("a.go", []byte("package a\nfunc A() {}\n"))
	b, _ := e.Extract("b.go", []byte("package b\nfunc B() {}\nfunc C() {}\n"))
	if len(a) != 1 || a[0].Name != "A" || a[0].Path != "a.go" {
		t.Errorf("a = %+v", a)
	}
	if len(b) != 2 || b[0].Name != "B" || b[1].Name != "C" {
		t.Errorf("b = %+v", b)
	}
}

func TestEndLineExcludesTrailingNewlineColumn(t *testing.T) {
	e := newExtractor(t)
	defs, err := e.Extract("a.go", []byte("package a\n\nfunc A() {\n}\n"))
	if err != nil || len(defs) != 1 {
		t.Fatalf("defs=%v err=%v", defs, err)
	}
	if defs[0].StartLine != 3 || defs[0].EndLine != 4 {
		t.Errorf("range = %d-%d, want 3-4", defs[0].StartLine, defs[0].EndLine)
	}
}

func TestDeclarationAndDocStarts(t *testing.T) {
	e := newExtractor(t)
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
	e := newExtractor(t)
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
	e := newExtractor(t)
	defs, err := e.Extract("a.go", nil)
	if err != nil || len(defs) != 0 {
		t.Errorf("defs=%v err=%v", defs, err)
	}
}

func TestContainerInSignature(t *testing.T) {
	e := newExtractor(t)
	defs, err := e.Extract("a.go", []byte("package a\ntype S struct { Field int }\ntype I interface { Read() }\ntype T[K any] struct{}\nfunc (s *S) Run() {}\nfunc (s (S)) Paren() {}\nfunc (t T[K]) Generic() {}\nfunc Free() {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, d := range defs {
		found[d.Name] = true
		if d.ContainerInSignature != (d.Name == "Run" || d.Name == "Paren" || d.Name == "Generic") {
			t.Errorf("%s: ContainerInSignature = %v", d.Name, d.ContainerInSignature)
		}
	}
	for _, name := range []string{"S", "Field", "I", "Read", "T", "Run", "Paren", "Generic", "Free"} {
		if !found[name] {
			t.Errorf("missing %s", name)
		}
	}
}
