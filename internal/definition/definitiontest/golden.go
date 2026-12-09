// Package definitiontest runs golden tests: each fixture is compared with the
// JSON Lines file of the same base name next to it.
package definitiontest

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

type golden struct {
	Kind          string   `json:"kind"`
	Subkind       string   `json:"subkind"`
	Name          string   `json:"name"`
	Container     *string  `json:"container"`
	QualifiedName string   `json:"qualified_name"`
	Signature     string   `json:"signature"`
	DeclaredType  string   `json:"declared_type,omitempty"`
	Exported      bool     `json:"exported"`
	Language      string   `json:"language"`
	Path          string   `json:"path"`
	StartLine     int      `json:"start_line"`
	EndLine       int      `json:"end_line"`
	DocStartLine  int      `json:"doc_start_line"`
	Docstrings    [][2]int `json:"docstrings,omitempty"`
}

func Serialize(t *testing.T, defs []definition.Definition) string {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, d := range defs {
		if strings.ContainsAny(d.Signature, "\r\n") || strings.ContainsAny(d.DeclaredType, "\r\n") {
			t.Errorf("multiline signature or declared type: %s", d.Name)
		}
		g := golden{
			Kind: string(d.Kind), Subkind: d.Subkind, Name: d.Name,
			QualifiedName: d.QualifiedName(), Signature: d.Signature,
			DeclaredType: d.DeclaredType, Exported: d.Exported,
			Language: d.Language, Path: d.Path,
			StartLine: d.StartLine, EndLine: d.EndLine, DocStartLine: d.DocStartLine,
		}
		for _, r := range d.Docstrings {
			g.Docstrings = append(g.Docstrings, [2]int{r.Start, r.End})
		}
		if d.Container != "" {
			c := d.Container
			g.Container = &c
		}
		if err := enc.Encode(g); err != nil {
			t.Fatal(err)
		}
	}
	return buf.String()
}

// Run extracts every file matching pattern with the extractor chosen for its
// path and compares the result with the fixture's .jsonl.
func Run(t *testing.T, pattern string, extractor func(path string) definition.Extractor) {
	t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures for %s: %v", pattern, err)
	}
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(strings.TrimSuffix(f, filepath.Ext(f)) + ".jsonl")
			if err != nil {
				t.Fatal(err)
			}
			defs, err := extractor(f).Extract(name, src)
			if err != nil {
				t.Fatalf("Extract: %v", err)
			}
			Compare(t, Serialize(t, defs), string(want))
		})
	}
}

// Retained compares fixtures after reusing the extractor and overwriting its input.
func Retained(t *testing.T, pattern string, extractor definition.Extractor) {
	t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures for %s: %v", pattern, err)
	}
	inputs := make([][]byte, len(files))
	size := 0
	for i, path := range files {
		inputs[i], err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		size = max(size, len(inputs[i]))
	}
	buf := make([]byte, size)
	results := make([][]definition.Definition, len(files))
	extractErrors := make([]error, len(files))
	for i, path := range files {
		src := buf[:copy(buf, inputs[i])]
		results[i], extractErrors[i] = extractor.Extract(filepath.Base(path), src)
		for j := range src {
			src[j] = 0xff
		}
	}
	for i, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			if err := extractErrors[i]; err != nil {
				t.Errorf("Extract: %v, want no error", err)
			}
			want, err := os.ReadFile(strings.TrimSuffix(path, filepath.Ext(path)) + ".jsonl")
			if err != nil {
				t.Fatal(err)
			}
			Compare(t, Serialize(t, results[i]), string(want))
		})
	}
}

// Compare reports the first differing lines of two JSON Lines texts.
func Compare(t *testing.T, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	gl, wl := strings.Split(got, "\n"), strings.Split(want, "\n")
	shown := 0
	for i := 0; (i < len(gl) || i < len(wl)) && shown < 5; i++ {
		var g, w string
		if i < len(gl) {
			g = gl[i]
		}
		if i < len(wl) {
			w = wl[i]
		}
		if g != w {
			shown++
			t.Errorf("line %d\n got: %s\nwant: %s", i+1, g, w)
		}
	}
}
