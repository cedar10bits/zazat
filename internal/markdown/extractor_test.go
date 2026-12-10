package markdown

import (
	"reflect"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/definition/definitiontest"
)

func TestGolden(t *testing.T) {
	e := New()
	for _, pattern := range []string{"testdata/*.md", "testdata/*.markdown"} {
		definitiontest.Run(t, pattern, func(string) definition.Extractor { return e })
		definitiontest.Retained(t, pattern, e)
	}
}

func TestContainerImplied(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []bool
	}{
		{"sole h1", "# Title\n## Section\n### Child\n", []bool{false, true, false}},
		{"two h1s", "# First\n## Section\n# Second\n## Section\n", []bool{false, false, false, false}},
		{"no h1", "## Section\n", []bool{false}},
		{"unnamed h1", "#\n## Orphan\n# Title\n##\n### Child\n", []bool{false, false, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defs, err := New().Extract("a.md", []byte(tc.src))
			if err != nil || len(defs) != len(tc.want) {
				t.Fatalf("defs=%+v err=%v", defs, err)
			}
			for i, d := range defs {
				if d.ContainerImplied != tc.want[i] {
					t.Errorf("%s: ContainerImplied=%v, want %v", d.Name, d.ContainerImplied, tc.want[i])
				}
			}
		})
	}
}

func TestMultilineSetextAndReuse(t *testing.T) {
	e := New()
	first, err := e.Extract("first.md", []byte("# Before\n##\n### Child\n"))
	if err != nil || len(first) != 2 || first[1].Container != "Before" {
		t.Fatalf("first: %+v, %v", first, err)
	}
	src := []byte("One\ntwo\n---\n\nbody\n")
	got, err := e.Extract("next.md", src)
	want, wantErr := New().Extract("next.md", src)
	if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) || len(got) != 1 || got[0].Name != "One two" || got[0].StartLine != 1 || got[0].EndLine != 5 {
		t.Fatalf("reused: %+v, %v; fresh: %+v, %v", got, err, want, wantErr)
	}
}

func TestFrontMatterAndEmptyBoundary(t *testing.T) {
	for _, src := range []string{"---\r\ntitle: x\r\n...\r\n# A\r\n##\r\n# B\r\n", "+++\ntitle = 'x'\n+++\n# A\n##\n# B\n"} {
		defs, err := New().Extract("a.md", []byte(src))
		if err != nil || len(defs) != 2 || defs[0].StartLine != 4 || defs[0].EndLine != 5 || defs[1].StartLine != 6 {
			t.Fatalf("%q: %+v %v", src, defs, err)
		}
	}
}

func TestBOMAndUnderscore(t *testing.T) {
	for _, src := range []string{"\ufeff# _\n## Child\n", "\ufeff---\ntitle: x\n---\n# _\n## Child\n"} {
		defs, err := New().Extract("a.md", []byte(src))
		start := 1
		if strings.Contains(src, "title:") {
			start = 4
		}
		if err != nil || len(defs) != 2 || defs[0].Name != "_" || defs[0].StartLine != start || defs[1].Container != "_" || defs[1].StartLine != start+1 {
			t.Fatalf("%q: %+v %v", src, defs, err)
		}
	}
}

func TestUnclosedFrontMatter(t *testing.T) {
	for _, src := range []string{"---\ntitle: x\n# Heading\n", "+++\ntitle = x\n# Heading\n"} {
		defs, err := New().Extract("a.md", []byte(src))
		if err != nil || len(defs) != 1 || defs[0].Name != "Heading" || defs[0].StartLine != 3 {
			t.Fatalf("%q: %+v %v", src, defs, err)
		}
	}
}

func TestSectionBoundaries(t *testing.T) {
	src := "# Parent\n## First\n```\n# Not a heading\n```\n\n## Second\n\n# Final\n\n\n"
	defs, err := New().Extract("a.md", []byte(src))
	if err != nil || len(defs) != 4 {
		t.Fatalf("defs=%+v err=%v", defs, err)
	}
	for i, end := range []int{8, 6, 8, 11} {
		if defs[i].EndLine != end {
			t.Errorf("%s: end=%d, want %d", defs[i].Name, defs[i].EndLine, end)
		}
	}
}

func TestSectionEndAtEOF(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		end       int
	}{
		{"no final LF", "# A\n\nx", 3},
		{"final LF", "# A\n\nx\n", 3},
		{"trailing blanks", "# A\r\nx\r\n\r\n\r\n", 4},
	} {
		defs, err := New().Extract("a.md", []byte(tc.src))
		if err != nil || len(defs) != 1 || defs[0].EndLine != tc.end {
			t.Errorf("%s: defs=%+v err=%v, want end %d", tc.name, defs, err, tc.end)
		}
	}
}
