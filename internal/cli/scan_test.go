package cli

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func TestExtractorInitializationReportedOnce(t *testing.T) {
	old := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(old)
	var calls atomic.Int32
	l := &language{name: "test", exts: []string{".fail"}, new: func() (extractor, error) { calls.Add(1); return nil, errors.New("broken") }}
	languages = append(languages, l)
	defer func() { languages = languages[:len(languages)-1] }()
	files := map[string]string{}
	for i := range 32 {
		files[fmt.Sprintf("%d.fail", i)] = ""
	}
	root := project(t, files)
	_, errout, code := run(t, root)
	if code != 2 || calls.Load() != 1 || strings.Count(errout, "init .fail extractor: broken") != 1 {
		t.Fatalf("calls=%d code=%d stderr=%q", calls.Load(), code, errout)
	}
}

func TestExtractorFailuresByGrammar(t *testing.T) {
	old := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(old)
	var first, second atomic.Int32
	a := &language{name: "python", exts: []string{".fakepy", ".fakepyi"}, new: func() (extractor, error) { first.Add(1); return nil, errors.New("first") }}
	b := &language{name: "other", exts: []string{".other"}, new: func() (extractor, error) { second.Add(1); return nil, errors.New("second") }}
	languages = append(languages, a, b)
	defer func() { languages = languages[:len(languages)-2] }()
	files := map[string]string{}
	for i := range 32 {
		files[fmt.Sprintf("%d.fakepyi", i)] = ""
		files[fmt.Sprintf("%d.other", i)] = ""
	}
	_, stderr, code := run(t, project(t, files))
	if code != 2 || first.Load() != 1 || second.Load() != 1 || len(lines(stderr)) != 2 || !strings.Contains(stderr, "init .fakepy extractor: first") || !strings.Contains(stderr, "init .other extractor: second") {
		t.Fatalf("%d %d %d %q", code, first.Load(), second.Load(), stderr)
	}
}

func TestPythonExtractorFailureUsesFirstExtension(t *testing.T) {
	var python *language
	for _, l := range languages {
		if l.name == "python" {
			python = l
			break
		}
	}
	if python == nil {
		t.Fatal("python grammar missing")
	}
	original := python.new
	defer func() { python.new = original }()
	python.new = func() (extractor, error) { return nil, errors.New("broken") }
	_, stderr, code := run(t, project(t, map[string]string{"stub.pyi": ""}))
	if code != 2 || stderr != "zazat: init .py extractor: broken\n" {
		t.Fatal(code, stderr)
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
	want := "zazat: skipped 1 minified file; use --include-minified to search them: admitted.js\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("code=%d stdout=%q stderr=%q, want notice %q", code, stdout, stderr, want)
	}
}
