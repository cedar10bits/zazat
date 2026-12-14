package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

func TestSortResultsStableWithinLine(t *testing.T) {
	defs := []result{
		{Definition: &definition.Definition{Path: "b.go", StartLine: 1, Name: "b"}},
		{Definition: &definition.Definition{Path: "a.go", StartLine: 3, Name: "first"}},
		{Definition: &definition.Definition{Path: "a.go", StartLine: 1, Name: "early"}},
		{Definition: &definition.Definition{Path: "a.go", StartLine: 3, Name: "second"}},
	}
	sortResults(defs)
	for i, want := range []string{"early", "first", "second", "b"} {
		if defs[i].Name != want {
			t.Errorf("position %d: got %s, want %s", i, defs[i].Name, want)
		}
	}
}

func TestMinified(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"empty", "", false},
		{"below", strings.Repeat("x", 999), false},
		{"threshold", strings.Repeat("x", 1000), true},
		{"trailing LF", strings.Repeat("x", 999) + "\n", true},
		{"trailing CRLF", strings.Repeat("x", 998) + "\r\n", true},
		{"multibyte", strings.Repeat("é", 500), true},
		{"unterminated second line", strings.Repeat("x", 1000) + "\ny", false},
		{"two lines", "x\n" + strings.Repeat("y", 1998), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := minified([]byte(tc.src)); got != tc.want {
				t.Errorf("minified = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestMinifiedWalk(t *testing.T) {
	long := strings.Repeat("x", 2100)
	files := map[string]string{
		"hand.js": "function Hand() {}\n",
		"long.go": "package p\nfunc GoLong() { _ = \"" + long + "\" }\n",
		"long.py": "def PythonLong(): return '" + long + "'\n",
	}
	for _, ext := range []string{"js", "jsx", "mjs", "cjs", "ts", "mts", "cts", "tsx"} {
		files["bundle."+ext] = "function Bundle() { return '" + long + "'; }\n"
	}
	root := project(t, files)
	stdout, stderr, code := run(t, root)
	wantNotice := "zazat: skipped 8 minified files; use --include-minified to search them: bundle.cjs, bundle.cts, bundle.js (+5 more)\n"
	if code != 0 || stderr != wantNotice {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	for _, path := range []string{"hand.js", "long.go", "long.py"} {
		if !strings.Contains(stdout, path+":") {
			t.Errorf("%s missing in %q", path, stdout)
		}
	}
	included, stderr, code := run(t, root, "--include-minified")
	if code != 0 || stderr != "" || strings.Count(included, "bundle.") != 8 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, included, stderr)
	}
	if want := strings.Join(lines(included)[8:], "\n") + "\n"; stdout != want {
		t.Errorf("default stdout = %q, want %q", stdout, want)
	}
	_, stderr, code = run(t, root, "--json")
	if code != 0 || stderr != wantNotice {
		t.Errorf("JSON code=%d stderr=%q", code, stderr)
	}
}

func TestMinifiedExplicit(t *testing.T) {
	root := project(t, map[string]string{
		"bundle.js": "function Bundle() { return '" + strings.Repeat("x", 1000) + "'; }\n",
	})
	for _, args := range [][]string{{"bundle.js"}, {"bundle.js:1"}, {".", "bundle.js"}, {".", "bundle.js:1"}} {
		stdout, stderr, code := run(t, root, args...)
		if code != 0 || stderr != "" || len(lines(stdout)) != 1 || !strings.Contains(stdout, "Bundle(") {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestMinifiedAfterSourceFilters(t *testing.T) {
	long := strings.Repeat("x", 1000)
	root := project(t, map[string]string{
		"admitted.js":   "function Wanted() { return 'needle" + long + "'; }\n",
		"wrong-name.js": "function Other() { return 'needle" + long + "'; }\n",
		"no-match.js":   "function Wanted() { return '" + long + "'; }\n",
	})
	stdout, stderr, code := run(t, root, "--name", "^Wanted$", "--grep", "needle")
	want := noMatchingDefinitionsNotice + "\nzazat: skipped 1 minified file; use --include-minified to search them: admitted.js\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("code=%d stdout=%q stderr=%q, want notice %q", code, stdout, stderr, want)
	}
}

func TestScanEmptyResults(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		args      []string
	}{
		{"nil definitions", "package p\n", nil},
		{"no matches", "package p\nfunc F() {}\n", []string{"--kind", "type"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := project(t, map[string]string{"x.go": tc.src})
			stdout, stderr, code := run(t, root, tc.args...)
			if code != 1 || stdout != "" || stderr != noDefinitionsNotice+"\n" {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}

func TestReadFile(t *testing.T) {
	root := project(t, map[string]string{"full": strings.Repeat("content", 1024), "empty": ""})
	buf := make([]byte, 0, 3)
	for _, name := range []string{"full", "empty", "missing", "."} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(root, name)
			want, wantErr := os.ReadFile(path)
			got, err := readFile(path, buf)
			if !bytes.Equal(got, want) || fmt.Sprint(err) != fmt.Sprint(wantErr) {
				t.Errorf("readFile returned %d bytes with %v; os.ReadFile returned %d bytes with %v", len(got), err, len(want), wantErr)
			}
			if got != nil {
				buf = got[:0]
			}
		})
	}
}

func TestBodyWithReusedReadBuffer(t *testing.T) {
	previous := runtime.GOMAXPROCS(2)
	t.Cleanup(func() { runtime.GOMAXPROCS(previous) })
	files := make(map[string]string)
	var want strings.Builder
	for i := range 200 {
		if i > 0 {
			want.WriteByte('\n')
		}
		path := fmt.Sprintf("f%03d.go", i)
		body := fmt.Sprintf("func F() { println(%d) }\n", i)
		files[path] = "package p\n" + body
		fmt.Fprintf(&want, "%s:2  func F()\n%s", path, body)
	}
	got, stderr, code := run(t, project(t, files), "--body", "--no-limit")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, got, lines(want.String())...)
}
