package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestTraversalOptionsAndSignature(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\nfunc Alpha() {}\n", "a_test.go": "package p\nfunc TestA() {}\n", "sub/b.go": "package p\nfunc Beta() {}\n"})
	for _, tc := range []struct {
		args         []string
		want, absent string
		code         int
	}{
		{[]string{"-g", "!*_test.go"}, "Alpha", "TestA", 0},
		{[]string{"-g", "sub/**"}, "Beta", "Alpha", 0},
		{[]string{"--max-depth", "1"}, "Alpha", "Beta", 0},
		{[]string{"--max-depth", "0"}, "", "Alpha", 1},
		{[]string{"--max-depth", "-1"}, "non-negative", "", 2},
		{[]string{"--sig", "alpha", "-i", "--no-signature"}, "Alpha", "Beta", 0},
		{[]string{"--sig", "["}, "invalid regexp", "", 2},
	} {
		out, err, code := run(t, root, tc.args...)
		if code != tc.code || !strings.Contains(out+err, tc.want) || (tc.absent != "" && strings.Contains(out+err, tc.absent)) {
			t.Errorf("%v: %d %q %q", tc.args, code, out, err)
		}
	}
	for _, glob := range []string{"x*[a-", "[/]", "/", "!/", "[ab]*[", "a[b]*c*["} {
		_, err, code := run(t, root, "-g", glob)
		if code != 2 || !strings.Contains(err, "invalid glob") {
			t.Errorf("%q: %d %q", glob, code, err)
		}
	}
	out, _, _ := run(t, root, "--help")
	for _, want := range []string{"'!...' excludes", "1: direct children only", "--sig", "--json", "JSON Lines output without an output budget or per-definition match cap", "PATH[:LINE[-END]]"} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q", want)
		}
	}
}

func TestJSONOutputModes(t *testing.T) {
	root := project(t, map[string]string{"a.py": "# C docs\nclass C:\n    \"\"\"Summary.\n    Detail.\n    \"\"\"\n    def m(self):\n        pass\n"})
	out, err, code := run(t, root, "--json", "--body")
	if code != 0 || err != "" {
		t.Fatalf("%d %s", code, err)
	}
	rows := strings.Split(strings.TrimSpace(out), "\n")
	if len(rows) != 2 {
		t.Fatal(out)
	}
	want := `{"kind":"type","subkind":"class","name":"C","container":null,"qualified_name":"C","signature":"class C","exported":true,"language":"python","path":"a.py","start_line":2,"end_line":7,"doc_start_line":1,"body":`
	if !strings.HasPrefix(rows[0], want) {
		t.Errorf("key order or null: %s", rows[0])
	}
	var first, second map[string]any
	if json.Unmarshal([]byte(rows[0]), &first) != nil || json.Unmarshal([]byte(rows[1]), &second) != nil {
		t.Fatal(out)
	}
	if !strings.Contains(first["body"].(string), "docstring lines") || !strings.Contains(second["body"].(string), "def m") {
		t.Errorf("bodies: %s", out)
	}
	out, _, _ = run(t, root, "--json", "--numbered-body", "--doc", "--no-signature")
	if strings.Contains(out, `"signature"`) || strings.Contains(out, `"declared_type"`) || strings.Contains(out, "docstring lines") || strings.Contains(out, `1\t`) || !strings.Contains(out, "# C docs") {
		t.Error(out)
	}
	out, _, _ = run(t, root, "--json")
	if strings.Contains(out, `"body"`) || strings.Contains(out, `"declared_type"`) {
		t.Error(out)
	}
}

func TestJSONBodyUnlimited(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def a(): pass\ndef b():\n" + strings.Repeat("    pass\n", 2000) + "def c(): pass\n"})
	out, stderr, code := run(t, root, "--json", "--body")
	rows := lines(out)
	if code != 0 || stderr != "" || len(out) <= outputBudget || len(rows) != 3 || !strings.Contains(rows[1], `"body":`) || strings.Contains(out, "body_lines_omitted") {
		t.Fatalf("code=%d stderr=%q bytes=%d rows=%d", code, stderr, len(out), len(rows))
	}
}

func TestLineRangeSelection(t *testing.T) {
	src := "// doc\nclass C {\n  x: number;\n  method() {\n    function local() {}\n  }\n}\nconst a = 1, b = 2;\n\n\n\n\n"
	root := project(t, map[string]string{"sub/b.ts": src, "other.go": "package p\nfunc Other() {}\n"})
	for _, tc := range []struct {
		args         []string
		want, absent string
		code         int
	}{
		{[]string{"sub/b.ts:1"}, "class C", "method", 0},
		{[]string{"sub/b.ts:3"}, "class C", "x:", 0},
		{[]string{"sub/b.ts:5"}, "method()", "class C", 0},
		{[]string{"sub/b.ts:5", "-k", "type"}, "class C", "method", 0},
		{[]string{"sub/b.ts:5", "--in", "C"}, "method()", "class C", 0},
		{[]string{"sub/b.ts:4-6"}, "method()", "class C", 0},
		{[]string{"sub/b.ts:8"}, "const a", "", 0},
		{[]string{"sub/b.ts:8"}, "const b", "", 0},
		{[]string{"sub/b.ts:5", "-g", "!*"}, "method()", "", 0},
		{[]string{"sub/b.ts:5", "--lang", "go"}, "", "method", 1},
		{[]string{"sub/b.ts:1:import { x } from \"../../lib/x\";"}, "class C", "", 0},
		{[]string{"sub/b.ts:foo:7"}, "to search by name", "", 2},
		{[]string{"sub/b.ts:0"}, "invalid line range", "", 2},
		{[]string{"sub/b.ts:5-3"}, "invalid line range", "", 2},
		{[]string{"sub:1"}, "lines can only be specified for files", "", 2},
		{[]string{"sub/b.ts:5", "sub/b.ts"}, "class C", "", 0},
		{[]string{"sub/b.ts:5", "sub"}, "class C", "", 0},
	} {
		out, err, code := run(t, root, tc.args...)
		if code != tc.code || !strings.Contains(out+err, tc.want) || (tc.absent != "" && strings.Contains(out+err, tc.absent)) {
			t.Errorf("%v: %d %q %q", tc.args, code, out, err)
		}
	}
	out, _, code := run(t, root, "sub/b.ts:4", "sub/b.ts:5")
	if code != 0 || strings.Count(out, "method()") != 1 {
		t.Errorf("dedup %d %q", code, out)
	}
	_, err, code := run(t, root, "sub/b.ts:12", "sub/b.ts:9", "sub/b.ts:9")
	want := noDefinitionsNotice + "\nzazat: sub/b.ts:9: no enclosing definition\nzazat: sub/b.ts:12: no enclosing definition\n"
	if code != 1 || err != want {
		t.Errorf("notes %d %q", code, err)
	}
}

func TestLinePathsAndFormats(t *testing.T) {
	root := project(t, map[string]string{"a.ts": "function outer() {\n  return 1;\n}\n"})
	for _, tc := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"a.ts:2: text", "--body"}, "return 1;", 0},
		{[]string{"a.ts:2", "--json", "--body"}, `"body":"function outer() {\n  return 1;\n}"`, 0},
		{[]string{"a.ts:200"}, "line out of range", 2},
		{[]string{"missing.ts", "missing.ts"}, "to search by name", 2},
	} {
		out, err, code := run(t, root, tc.args...)
		if code != tc.code || !strings.Contains(out+err, tc.want) {
			t.Errorf("%v: %d %q %q", tc.args, code, out, err)
		}
	}
}

func TestLinePathsWithLiteralColons(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reserves colons in file names for alternate data streams")
	}
	root := project(t, map[string]string{
		"a.ts": "function outer() {}\n", "a.ts:7": "function literal() {}\n",
		"name:part.ts": "function colon() {}\n",
	})
	out, err, code := run(t, root, "a.ts:7")
	if code != 2 || !strings.Contains(err, "unsupported file type") {
		t.Errorf("a.ts:7: %d %q %q", code, out, err)
	}
	out, err, code = run(t, root, "name:part.ts:1:4")
	if code != 0 || !strings.Contains(out, "function colon") {
		t.Errorf("name:part.ts:1:4: %d %q %q", code, out, err)
	}
}

func TestJSONDeclaredType(t *testing.T) {
	root := project(t, map[string]string{"a.ts": "class C {\n x: number;\n}\n"})
	out, err, code := run(t, root, "--json", "-k", "field")
	if code != 0 || err != "" || !strings.Contains(out, `"signature":"x: number","declared_type":"number","exported"`) {
		t.Fatalf("%d %q %q", code, out, err)
	}
	out, _, _ = run(t, root, "--json", "-k", "field", "--no-signature")
	if strings.Contains(out, `"declared_type"`) || strings.Contains(out, `"signature"`) {
		t.Fatal(out)
	}
}

func TestRawLineSuffixAndCleanedPaths(t *testing.T) {
	root := project(t, map[string]string{
		"sub/b.go": "package p\n\n\nfunc B() {}\n", "sub/s.go": "package p\nfunc Wrong() {}\n",
		"a.go": "package p\nfunc A() {}\n", "x.go": "package p\nfunc Right() {}\n",
		"target/x.go": "package p\nfunc WrongSymlink() {}\n", "target/dir/placeholder": "",
	})
	for _, tc := range []struct{ path, want, absent string }{
		{"sub/b.go:4:see ../../s.go:2", "func B", "Wrong"},
		{"sub/b.go:4:cd x/..:1", "func B", "lines can only"},
		{"nodir/../a.go", "func A", ""},
		{"a.go/", "func A", ""},
	} {
		out, err, code := run(t, root, tc.path)
		if code != 0 || !strings.Contains(out, tc.want) || (tc.absent != "" && strings.Contains(out+err, tc.absent)) {
			t.Errorf("%s: %d %q %q", tc.path, code, out, err)
		}
	}
	t.Run("symlink", func(t *testing.T) {
		if err := os.Symlink(filepath.Join(root, "target", "dir"), filepath.Join(root, "link")); err != nil {
			t.Skip(err)
		}
		out, err, code := run(t, root, "link/../x.go")
		if code != 0 || !strings.Contains(out, "func Right") || strings.Contains(out+err, "WrongSymlink") {
			t.Errorf("link/../x.go: %d %q %q", code, out, err)
		}
	})
}

func TestLineErrorsContinueAndSort(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def f(): pass\n\n", "b.py": "def b(): pass\n"})
	out, err, code := run(t, root, "a.py:1000", "a.py:900", "b.py:1")
	if code != 2 || !strings.Contains(out, "def b") || !strings.Contains(err, "a.py:900: line out of range") || strings.Index(err, "a.py:900:") > strings.Index(err, "a.py:1000:") {
		t.Errorf("%d %q %q", code, out, err)
	}
	out, err, code = run(t, root, "a.py:2", "b.py:1")
	if code != 0 || !strings.Contains(out, "def b") || !strings.Contains(err, "no enclosing definition") {
		t.Errorf("%d %q %q", code, out, err)
	}
}

func TestDepthPerPathAndLineOverride(t *testing.T) {
	root := project(t, map[string]string{"top.go": "package p\nfunc Top() {}\n", "sub/a.go": "package p\nfunc A() {}\n", "sub/deep/b.go": "package p\nfunc B() {}\n"})
	out, err, code := run(t, root, ".", "sub", "--max-depth", "1")
	if code != 0 || err != "" || !strings.Contains(out, "func Top") || !strings.Contains(out, "func A") || strings.Contains(out, "func B") {
		t.Errorf("%d %q %q", code, out, err)
	}
	out, err, code = run(t, root, "sub/deep/b.go:2", "--max-depth", "0")
	if code != 0 || err != "" || !strings.Contains(out, "func B") {
		t.Errorf("%d %q %q", code, out, err)
	}
}

func TestBodyCRRemoval(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\r\nfunc A() {\r\n println(1)\r\n}\r\n"})
	for _, args := range [][]string{{"--body"}, {"--numbered-body"}, {"--json", "--body"}} {
		out, err, code := run(t, root, args...)
		if code != 0 || err != "" || strings.Contains(out, "\r") || strings.Contains(out, `\r`) || !strings.Contains(out, "println(1)") {
			t.Errorf("%v: %d %q %q", args, code, out, err)
		}
	}
}

func TestRangeNoticesAndInvalidArgument(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\n" + strings.Repeat("\n", 20)})
	_, err, code := run(t, root, "a.go:9-14", "a.go:9-10", "a.go:9", "a.go:9-14")
	want := noDefinitionsNotice + "\nzazat: a.go:9: no enclosing definition\nzazat: a.go:9-10: no enclosing definition\nzazat: a.go:9-14: no enclosing definition\n"
	if code != 1 || err != want {
		t.Fatalf("%d %q", code, err)
	}
	for _, arg := range []string{"a.go:0", "a.go:9-2:source"} {
		_, err, code = run(t, root, arg)
		if code != 2 || !strings.Contains(err, arg+": invalid line range") {
			t.Errorf("%s: %d %q", arg, code, err)
		}
	}
	out, _, _ := run(t, root, "--help")
	if !strings.Contains(out, "append :LINE[-END]") {
		t.Error(out)
	}
}

func TestLinePathCleanedDirectory(t *testing.T) {
	root := project(t, map[string]string{"target/dir/keep": "", "target/x.go": "package p\nfunc X() {}\n", "x.go/keep": ""})
	if err := os.Symlink(filepath.Join(root, "target", "dir"), filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	_, err, code := run(t, root, "link/../x.go:2")
	if code != 2 || !strings.Contains(err, "lines can only be specified for files") {
		t.Fatalf("%d %q", code, err)
	}
}

func TestHiddenFlagTraversal(t *testing.T) {
	root := project(t, map[string]string{".gitignore": ".ignored.go\n", ".ignored.go": "package p\nfunc Ignored() {}\n", ".hidden.go": "package p\nfunc Hidden() {}\n", ".git/secret.go": "package p\nfunc Secret() {}\n", "main.go": "package p\nfunc Main() {}\n"})
	out, stderr, code := run(t, root, "--hidden", "--no-signature")
	if code != 0 || stderr != "" {
		t.Fatal(code, stderr)
	}
	expectLines(t, out, ".hidden.go:2  function  Hidden", "main.go:2  function  Main")
}

func TestNoIgnoreFlag(t *testing.T) {
	root := project(t, map[string]string{".gitignore": "ignored.go\n.hidden.go\n", "ignored.go": "package p\nfunc Ignored() {}\n", ".hidden.go": "package p\nfunc Hidden() {}\n", "main.go": "package p\nfunc Main() {}\n"})
	out, stderr, code := run(t, root, "--no-ignore", "--no-signature")
	if code != 0 || stderr != "" {
		t.Fatal(code, stderr)
	}
	expectLines(t, out, "ignored.go:2  function  Ignored", "main.go:2  function  Main")
	out, stderr, code = run(t, root, "--no-ignore", "--hidden", "--no-signature")
	if code != 0 || stderr != "" {
		t.Fatal(code, stderr)
	}
	expectLines(t, out, ".hidden.go:2  function  Hidden", "ignored.go:2  function  Ignored", "main.go:2  function  Main")
}

func TestGrepDocCommentMatchStartsHeadingAtDoc(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\n\n// needle docs\nfunc A() {\n\tx := 1\n}\n\nfunc B() {\n\t// needle body\n}\n"})
	stdout, _, code := run(t, root, "a.go", "--grep", "needle", "-k", "function")
	want := "3-6  func A()\n3\t// needle docs\n8-10  func B()\n9\t\t// needle body\n"
	if code != 0 || stdout != want {
		t.Errorf("code=%d stdout=%q want %q", code, stdout, want)
	}
}

func TestRejectFlagValueAsSeparateArgument(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A() {}\nfunc Bx() {}\n"})
	for _, args := range [][]string{{"--name", "-i"}, {"--grep", "--body"}, {"-Q", "-k"}, {"--sig", "--help"}, {"--in", "-h"}, {"-g", "--hidden"}, {"--name", "--name"}, {"--name", "-F"}, {"--grep", "-w"}} {
		stdout, stderr, code := run(t, root, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, args[0]+"="+args[1]) {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	for _, args := range [][]string{{"--name=-i"}, {"--name", "-foo"}, {"--grep=--body"}, {"a.go", "--", "--name", "-i"}} {
		_, stderr, code := run(t, root, args...)
		if code == 2 && strings.Contains(stderr, "is a zazat flag") {
			t.Errorf("%v rejected: %q", args, stderr)
		}
	}
}

func TestGrepDocCommentMatchStartsDedupedHeadingAtDoc(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\n\n// needle docs\nvar F, G int\n"})
	stdout, _, code := run(t, root, "a.go", "--grep", "needle", "-k", "variable")
	want := "3-4  var F int\n3\t// needle docs\n3-4  var G int\n"
	if code != 0 || stdout != want {
		t.Errorf("code=%d stdout=%q want %q", code, stdout, want)
	}
}

func TestExportedAndUnexportedConflict(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A() {}\n"})
	stdout, stderr, code := run(t, root, "--exported", "--unexported")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "--exported and --unexported cannot be used together") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestUnexportedVisibility(t *testing.T) {
	root := project(t, map[string]string{
		"a.py":  "__all__ = ['pub']\ndef pub(): pass\ndef hidden(): pass\n",
		"b.md":  "# Title\n",
		"c.cjs": "function top() {}\nmodule.exports = top\n",
	})
	out, _, code := run(t, root, "--unexported", "--no-signature")
	if code != 0 || !strings.Contains(out, "a.py:3  function  hidden") || strings.Contains(out, "pub") || strings.Contains(out, "b.md") || strings.Contains(out, "c.cjs:1  function  top") {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestFixedAndWordApplyToEveryPattern(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A(x int) { _ = \"a.b\" }\nfunc Ab() { _ = \"axb\" }\n"})
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"--grep", "a.b"}, []string{"a.go:2  func A(x int)", "a.go:3  func Ab()"}},
		{[]string{"-F", "--grep", "a.b"}, []string{"a.go:2  func A(x int)"}},
		{[]string{"-w", "--grep", "a.b"}, []string{"a.go:2  func A(x int)", "a.go:3  func Ab()"}},
		{[]string{"-w", "--grep", "a.b|ab"}, []string{"a.go:2  func A(x int)", "a.go:3  func Ab()"}},
		{[]string{"-w", "--grep", "ax"}, nil},
		{[]string{"-wF", "--sig", "x in"}, nil},
		{[]string{"-F", "--sig", "x in"}, []string{"a.go:2  func A(x int)"}},
		{[]string{"-w", "-Q", "A"}, []string{"a.go:2  func A(x int)"}},
		{[]string{"-w", "--name", "a", "-i"}, []string{"a.go:2  func A(x int)"}},
		{[]string{"--name", "a", "-i"}, []string{"a.go:2  func A(x int)", "a.go:3  func Ab()"}},
	} {
		out, _, _ := run(t, root, append([]string{".", "--no-limit"}, tc.args...)...)
		var got []string
		for line := range strings.SplitSeq(out, "\n") {
			if strings.HasPrefix(line, "a.go:") {
				got = append(got, line)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%v: got %q, want %q", tc.args, got, tc.want)
		}
	}
	if _, stderr, code := run(t, root, "-F", "--name", "("); code != 1 {
		t.Errorf("fixed paren: code=%d stderr=%q", code, stderr)
	}
	for _, args := range [][]string{{"-w", "--name", "a)|(b"}, {"-w", "-i", "--grep", "a)|(b"}} {
		if _, stderr, code := run(t, root, args...); code != 2 || !strings.Contains(stderr, "invalid regexp for") {
			t.Errorf("%v: code=%d stderr=%q", args, code, stderr)
		}
	}
	if _, _, code := run(t, root, "--name", "("); code != 2 {
		t.Errorf("unfixed paren: code=%d", code)
	}
}

func TestRepeatedSingleFilters(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\nfunc A() {}\n"})
	for _, args := range [][]string{
		{"--name=a", "--name", "b"}, {"--sig", "a", "--sig=b"},
		{"-Q", "a", "--qualified", "b"}, {"--qualified=a", "-Q", "b"},
		{"--in", "a", "--in", "b"}, {"--grep", "a", "--grep", "b"},
	} {
		_, stderr, code := run(t, root, args...)
		flag, _, _ := strings.Cut(args[0], "=")
		if flag == "-Q" {
			flag = "--qualified"
		}
		if code != 2 || stderr != "zazat: "+flag+" cannot be repeated\n" {
			t.Errorf("%v: %d %q", args, code, stderr)
		}
	}
}

func TestCommonJSFilters(t *testing.T) {
	root := project(t, map[string]string{"a.cjs": "function top() {}\nfunction hidden() {}\nmodule.exports = top\nexports.add = function() {\n  return marker;\n};\nFoo.prototype.run = function() {};\nFoo.prototype.state = 1;\n"})
	cases := []struct {
		args         []string
		want, absent []string
	}{
		{[]string{"--exported"}, []string{"top", "exports.add", "Foo.prototype.run"}, []string{"hidden"}},
		{[]string{"--unexported"}, []string{"hidden"}, []string{"top", "exports.add"}},
		{[]string{"--in", "Foo"}, []string{"Foo.prototype.run", "Foo.prototype.state"}, []string{"top", "exports.add"}},
		{[]string{"-Q", "^Foo\\.run$"}, []string{"Foo.prototype.run"}, []string{"state", "top"}},
		{[]string{"a.cjs:5"}, []string{"exports.add"}, []string{"top", "Foo.prototype.run"}},
		{[]string{"--grep", "marker"}, []string{"exports.add", "marker"}, []string{"top", "Foo.prototype.run"}},
	}
	for _, c := range cases {
		out, stderr, code := run(t, root, c.args...)
		if code != 0 {
			t.Errorf("%v: code=%d stderr=%s", c.args, code, stderr)
		}
		for _, s := range c.want {
			if !strings.Contains(out, s) {
				t.Errorf("%v: missing %q in %q", c.args, s, out)
			}
		}
		for _, s := range c.absent {
			if strings.Contains(out, s) {
				t.Errorf("%v: unexpected %q in %q", c.args, s, out)
			}
		}
	}
}
