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
