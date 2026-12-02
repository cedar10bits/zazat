package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type benchmarkGroup struct {
	name string
	dir  string
	exts map[string]bool
}

type benchmarkFile struct {
	path string
	src  []byte
}

var benchmarkGroups = []benchmarkGroup{
	{"Go", "../golang/testdata", map[string]bool{".go": true}},
	{"Python", "../python/testdata", map[string]bool{".py": true, ".pyi": true}},
	{"TypeScript", "../jsts/testdata", map[string]bool{".ts": true}},
	{"TSX", "../jsts/testdata", map[string]bool{".tsx": true}},
	{"JavaScript", "../jsts/testdata", map[string]bool{".js": true}},
	{"JSX", "../jsts/testdata", map[string]bool{".jsx": true}},
}

func benchmarkFiles(tb testing.TB, group benchmarkGroup) []benchmarkFile {
	tb.Helper()
	entries, err := os.ReadDir(group.dir)
	if err != nil {
		tb.Fatal(err)
	}
	var files []benchmarkFile
	for _, entry := range entries {
		if entry.IsDir() || !group.exts[filepath.Ext(entry.Name())] {
			continue
		}
		path := filepath.Join(group.dir, entry.Name())
		src, err := os.ReadFile(path)
		if err != nil {
			tb.Fatal(err)
		}
		files = append(files, benchmarkFile{path, src})
	}
	if len(files) == 0 {
		tb.Fatalf("no fixtures in %s", group.dir)
	}
	return files
}

func TestBenchmarkFixtures(t *testing.T) {
	for _, group := range benchmarkGroups {
		t.Run(group.name, func(t *testing.T) {
			files := benchmarkFiles(t, group)
			lang := languageFor(files[0].path)
			if lang == nil {
				t.Fatalf("no language for %s", files[0].path)
			}
			ex, err := lang.new()
			if err != nil {
				t.Fatal(err)
			}
			defer ex.Close()
			for _, file := range files {
				if languageFor(file.path) != lang {
					t.Errorf("%s uses a different extractor", file.path)
					continue
				}
				_, err := ex.Extract(file.path, file.src)
				if err != nil {
					t.Errorf("%s: %v", file.path, err)
				}
			}
		})
	}
}

func BenchmarkExtract(b *testing.B) {
	for _, group := range benchmarkGroups {
		b.Run(group.name, func(b *testing.B) {
			files := benchmarkFiles(b, group)
			lang := languageFor(files[0].path)
			if lang == nil {
				b.Fatalf("no language for %s", files[0].path)
			}
			ex, err := lang.new()
			if err != nil {
				b.Fatal(err)
			}
			defer ex.Close()
			var size int64
			for _, file := range files {
				if languageFor(file.path) != lang {
					b.Fatalf("%s uses a different extractor", file.path)
				}
				size += int64(len(file.src))
			}
			b.SetBytes(size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				for _, file := range files {
					if _, err := ex.Extract(file.path, file.src); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.StopTimer()
		})
	}
}

func wideSource(ext string, n int) []byte {
	var b strings.Builder
	switch ext {
	case ".go":
		b.WriteString("package p\n\nfunc F(")
		for i := range n {
			fmt.Fprintf(&b, "a%d int, ", i)
		}
		b.WriteString(") {}\n")
	case ".py":
		b.WriteString("def f(")
		for i := range n {
			fmt.Fprintf(&b, "a%d: int = %d, ", i, i)
		}
		b.WriteString("):\n    pass\n")
	case ".ts":
		b.WriteString("export function f(")
		for i := range n {
			fmt.Fprintf(&b, "a%d: number, ", i)
		}
		b.WriteString("): void {}\n")
	}
	return []byte(b.String())
}

func BenchmarkExtractWide(b *testing.B) {
	for _, ext := range []string{".go", ".py", ".ts"} {
		for _, n := range []int{1000, 4000, 16000} {
			b.Run(fmt.Sprintf("%s/%d", ext[1:], n), func(b *testing.B) {
				path := "wide" + ext
				src := wideSource(ext, n)
				ex, err := languageFor(path).new()
				if err != nil {
					b.Fatal(err)
				}
				defer ex.Close()
				defs, err := ex.Extract(path, src)
				if err != nil || len(defs) == 0 {
					b.Fatalf("defs=%d err=%v", len(defs), err)
				}
				b.SetBytes(int64(len(src)))
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := ex.Extract(path, src); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
