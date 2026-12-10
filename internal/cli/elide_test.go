package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

func TestContainerElision(t *testing.T) {
	root := project(t, map[string]string{
		"a.py": "class A:\n    def first(self): pass\nclass A:\n    def second(self): pass\n",
		"b.ts": "class B { method() {} }\n",
		"c.md": "# First\n## Section\n### Child\n# Second\n## Other\n",
		"d.go": "package p\ntype D struct {\n Field int\n}\n",
	})
	for _, tc := range []struct {
		name             string
		args             []string
		contains, absent []string
	}{
		{"all", []string{"-k", "type,method,field,heading"}, []string{"a.py:2  def first(self)", "a.py:4  def second(self)", "b.ts:1  method()", "c.md:3  ### Child", "d.go:3  Field int"}, []string{"[A]", "[B]", "[Section]", "[D]"}},
		{"name", []string{"a.py", "--name", "first"}, []string{"[A] def first(self)"}, nil},
		{"kind", []string{"a.py", "-k", "method"}, []string{"[A] def first(self)", "[A] def second(self)"}, nil},
		{"field only", []string{"d.go", "-k", "field"}, []string{"[D] Field int"}, nil},
		{"line", []string{"a.py:2"}, []string{"[A] def first(self)"}, nil},
		{"body", []string{"a.py", "--body"}, []string{"2  def first(self)"}, []string{"[A]"}},
		{"numbered body", []string{"a.py", "--numbered-body"}, []string{"2  def first(self)"}, []string{"[A]"}},
		{"grep", []string{"a.py", "--grep", "class|def"}, []string{"1-2  class A", "2  def first(self)"}, []string{"[A]"}},
		{"grep child only", []string{"a.py", "--grep", "second"}, []string{"[A] def second(self)"}, nil},
		{"long", []string{"a.py", "--long"}, []string{"method  A.first  def first(self)"}, nil},
		{"no signature", []string{"a.py", "--no-signature"}, []string{"method  A.first"}, nil},
		{"json", []string{"a.py", "--json"}, []string{`"container":"A","qualified_name":"A.first"`}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := run(t, root, tc.args...)
			if code != 0 || stderr != "" {
				t.Fatalf("code=%d stderr=%q", code, stderr)
			}
			for _, s := range tc.contains {
				if !strings.Contains(out, s) {
					t.Errorf("missing %q in %q", s, out)
				}
			}
			for _, s := range tc.absent {
				if strings.Contains(out, s) {
					t.Errorf("unexpected %q in %q", s, out)
				}
			}
		})
	}
}

func TestContainerTrackerResetsForEachFile(t *testing.T) {
	var out bytes.Buffer
	w := definitionWriter{out: &out}
	w.write([]result{{Definition: &definition.Definition{Path: "a.py", Name: "A", Signature: "class A", StartLine: 1, EndLine: 10}}}, nil)
	w.write([]result{{Definition: &definition.Definition{Path: "b.py", Name: "m", Container: "A", Signature: "def m", StartLine: 2, EndLine: 2}}}, nil)
	if !strings.Contains(out.String(), "b.py:2  [A] def m") {
		t.Fatal(out.String())
	}
}

func TestContainerTrackerRangesAndNames(t *testing.T) {
	d := func(name, container, language string, start, end int) *definition.Definition {
		return &definition.Definition{Name: name, Container: container, Language: language, StartLine: start, EndLine: end}
	}
	var tracker containerTracker
	for _, tc := range []struct {
		d    *definition.Definition
		want bool
	}{
		{d("A", "", "python", 1, 3), false},
		{d("first", "A", "python", 2, 2), true},
		{d("second", "A", "python", 4, 4), false},
		{d("A", "", "python", 5, 7), false},
		{d("second", "A", "python", 6, 6), true},
		{d("Inner", "Outer", "python", 8, 12), false},
		{d("method", "Inner", "python", 9, 9), false},
		{d("method", "Outer.Inner", "python", 10, 10), true},
		{d("Heading", "Parent", "markdown", 13, 15), false},
		{d("Child", "Heading", "markdown", 14, 14), true},
	} {
		if got := tracker.printed(tc.d); got != tc.want {
			t.Errorf("%+v: got %v, want %v", tc.d, got, tc.want)
		}
	}
}
