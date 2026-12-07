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
