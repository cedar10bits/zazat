package python

import (
	"errors"
	"os"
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
	extracttest.Run(t, "testdata/*.py", func(string) definition.Extractor { return e })
	extracttest.Run(t, "testdata/*.pyi", func(string) definition.Extractor { return e })
}

func TestSyntaxError(t *testing.T) {
	e := newExtractor(t)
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
	defs, err := newExtractor(t).Extract("instance_attrs.py", src)
	if !errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("err = %v, want ErrSyntax", err)
	}
	extracttest.Compare(t, extracttest.Serialize(t, defs), string(want))
}

func TestAllWithoutAssignmentStartsEmpty(t *testing.T) {
	e := newExtractor(t)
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

func TestAllReassignmentResets(t *testing.T) {
	e := newExtractor(t)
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
	e := newExtractor(t)
	defs, err := e.Extract("a.py", []byte("def f(x=\"\"\"a\nb\"\"\"):\n    pass\n"))
	if err != nil || len(defs) != 1 || defs[0].Signature != "def f(x=…)" {
		t.Errorf("defs=%+v err=%v", defs, err)
	}
}
