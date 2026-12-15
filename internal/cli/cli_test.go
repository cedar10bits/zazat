package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func run(t *testing.T, cwd string, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, cwd, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func lines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func expectLines(t *testing.T, got string, want ...string) {
	t.Helper()
	if g, w := strings.Join(lines(got), "\n"), strings.Join(want, "\n"); g != w {
		t.Errorf("stdout:\n%s\nwant:\n%s", g, w)
	}
}

const userSrc = `package user

type User struct {
	Name string
	age  int
}

type Admin struct{ User }

func NewUser() *User { return nil }

func (u *User) Rename(n string) error { return nil }

func (u User) id() int { return 0 }

func (a *Admin) Rename(n string) error { return nil }

const MaxUsers = 10

var registry map[string]User
`

func TestOutputFormatAndOrder(t *testing.T) {
	root := project(t, map[string]string{"user.go": userSrc, "a/z.go": "package a\nfunc Z() {}\n", "a/b.go": "package a\n\nfunc B() {}\n"})
	stdout, stderr, code := run(t, root, ".")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, stdout,
		"a/b.go:3  func B()",
		"a/z.go:2  func Z()",
		"user.go:3-6  type User struct",
		"user.go:8  type Admin struct",
		"user.go:10  func NewUser() *User",
		"user.go:12  func (u *User) Rename(n string) error",
		"user.go:14  func (u User) id() int",
		"user.go:16  func (a *Admin) Rename(n string) error",
		"user.go:18  const MaxUsers = 10",
		"user.go:20  var registry map[string]User",
	)
}

func TestAppendLine(t *testing.T) {
	d := definition.Definition{Path: "u.py", StartLine: 3, EndLine: 5, Kind: definition.Method, Name: "run", Container: "Outer.Inner", Signature: "def run(self)"}
	for _, tc := range []struct {
		name   string
		format lineFormat
		want   string
	}{
		{"default", lineFormat{}, "u.py:3-5  [Outer.Inner] def run(self)"},
		{"omit path", lineFormat{omitPath: true}, "3-5  [Outer.Inner] def run(self)"},
		{"known", lineFormat{containerKnown: true}, "u.py:3-5  def run(self)"},
		{"long", lineFormat{long: true, containerKnown: true}, "u.py:3-5  method  Outer.Inner.run  def run(self)"},
		{"no signature", lineFormat{noSignature: true, containerKnown: true}, "u.py:3-5  method  Outer.Inner.run"},
		{"both", lineFormat{long: true, noSignature: true, containerKnown: true}, "u.py:3-5  method  Outer.Inner.run"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(appendLine([]byte("prefix "), &d, tc.format)); got != "prefix "+tc.want+"\n" {
				t.Errorf("got %q, want %q", got, "prefix "+tc.want+"\n")
			}
		})
	}
	d.StartLine, d.DocStartLine, d.EndLine = 5, 3, 5
	for _, tc := range []struct {
		format lineFormat
		want   string
	}{
		{lineFormat{}, "u.py:5  [Outer.Inner] def run(self)\n"},
		{lineFormat{omitPath: true}, "5  [Outer.Inner] def run(self)\n"},
		{lineFormat{doc: true, omitPath: true}, "3-5  [Outer.Inner] def run(self)\n"},
	} {
		if got := string(appendLine(nil, &d, tc.format)); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	d.StartLine, d.EndLine = 3, 5
	d.Container = ""
	if got := string(appendLine(nil, &d, lineFormat{})); got != "u.py:3-5  def run(self)\n" {
		t.Errorf("got %q", got)
	}
}

func TestLocationFormatting(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\n// Doc.\nfunc A() {}\n", "b.go": "package p\nfunc B() {}\n"})
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"file", []string{"a.go"}, "3  func A()\n"},
		{"line", []string{"a.go:3"}, "3  func A()\n"},
		{"doc", []string{"a.go", "--doc"}, "2-3  func A()\n"},
		{"directory", []string{"."}, "a.go:3  func A()\nb.go:2  func B()\n"},
		{"two files", []string{"a.go", "b.go"}, "a.go:3  func A()\nb.go:2  func B()\n"},
		{"duplicate arguments", []string{"a.go", "a.go"}, "a.go:3  func A()\n"},
		{"body", []string{"a.go", "--body"}, "3  func A()\nfunc A() {}\n"},
		{"numbered body", []string{"a.go", "--numbered-body"}, "3  func A()\n3\tfunc A() {}\n"},
		{"grep", []string{"a.go", "--grep", "func"}, "3  func A()\n3\tfunc A() {}\n"},
		{"long", []string{"a.go", "--long"}, "3  function  A  func A()\n"},
		{"no signature", []string{"a.go", "--no-signature"}, "3  function  A\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := run(t, root, tc.args...)
			if code != 0 || stderr != "" || out != tc.want {
				t.Fatalf("code=%d stderr=%q output=%q, want %q", code, stderr, out, tc.want)
			}
		})
	}
	file, _, code := run(t, root, "a.go", "--json")
	dir, _, dirCode := run(t, root, ".", "--json", "--name", "^A$")
	if code != 0 || dirCode != 0 || file != dir || !strings.Contains(file, `"path":"a.go"`) {
		t.Fatalf("file JSON=%q directory JSON=%q", file, dir)
	}
}

func TestOutputModes(t *testing.T) {
	root := project(t, map[string]string{
		"a.go": "package p\ntype Reader interface { Read(p []byte) (int, error) }\nfunc helper() {}\n",
		"b.py": "class Outer:\n    class Inner:\n        def run(self): pass\n",
		"c.ts": "class User {\n  constructor(public id: number) {}\n}\nenum Color { Green = 2 }\n",
	})
	for _, tc := range []struct {
		name       string
		args, want []string
	}{
		{"default", []string{"-k", "type,method,function,field,constant"}, []string{
			"a.go:2  type Reader interface", "a.go:2  Read(p []byte) (int, error)", "a.go:3  func helper()",
			"b.py:1-3  class Outer", "b.py:2-3  class Inner", "b.py:3  def run(self)",
			"c.ts:1-3  class User", "c.ts:2  constructor(public id: number)", "c.ts:2  public id: number", "c.ts:4  enum Color", "c.ts:4  Green = 2",
		}},
		{"long", []string{"--long", "--in", "Outer.Inner"}, []string{"b.py:3  method  Outer.Inner.run  def run(self)"}},
		{"no signature", []string{"--no-signature", "--in", "Outer.Inner"}, []string{"b.py:3  method  Outer.Inner.run"}},
		{"both", []string{"--long", "--no-signature", "--in", "Outer.Inner"}, []string{"b.py:3  method  Outer.Inner.run"}},
		{"filtered default", []string{"--in", "Outer.Inner"}, []string{"b.py:3  def run(self)"}},
		{"qualified retains container", []string{"-Q", `^Outer\.Inner\.`}, []string{"b.py:3  [Outer.Inner] def run(self)"}},
		{"field filtered", []string{"--in", "User", "-k", "field"}, []string{"c.ts:2  public id: number"}},
		{"interface filtered", []string{"--in", "Reader"}, []string{"a.go:2  Read(p []byte) (int, error)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err, code := run(t, root, tc.args...)
			if code != 0 || err != "" {
				t.Fatalf("code=%d stderr=%q", code, err)
			}
			expectLines(t, out, tc.want...)
		})
	}
}

func TestDocAndBodyModes(t *testing.T) {
	root := project(t, map[string]string{
		"widget.ts": "class Widget {\n  // Handles clicks.\n  @First()\n  // Between.\n  @Second()\n\n  click(): void {}\n}\n",
	})
	body := []string{"  @First()", "  // Between.", "  @Second()", "", "  click(): void {}"}
	numbered := []string{"3\t  @First()", "4\t  // Between.", "5\t  @Second()", "6\t", "7\t  click(): void {}"}
	for _, tc := range []struct {
		name       string
		args, want []string
	}{
		{"default", nil, []string{"widget.ts:3-7  click(): void"}},
		{"doc", []string{"--doc"}, []string{"widget.ts:2-7  click(): void"}},
		{"body", []string{"--body"}, append([]string{"widget.ts:3-7  click(): void"}, body...)},
		{"numbered body", []string{"--numbered-body"}, append([]string{"widget.ts:3-7  click(): void"}, numbered...)},
		{"body and numbered body", []string{"--body", "--numbered-body"}, append([]string{"widget.ts:3-7  click(): void"}, numbered...)},
		{"long doc body", []string{"--body", "--doc", "--long"}, append([]string{"widget.ts:2-7  method  Widget.click  click(): void", "  // Handles clicks."}, body...)},
		{"no signature body", []string{"--body", "--no-signature"}, append([]string{"widget.ts:3-7  method  Widget.click"}, body...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := run(t, root, append([]string{"--in", "Widget"}, tc.args...)...)
			if code != 0 || stderr != "" {
				t.Fatalf("code=%d stderr=%q", code, stderr)
			}
			expectLines(t, out, tc.want...)
		})
	}
}

func TestBodyNestedAndSharedRanges(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\n// Type doc.\ntype T struct {\n\t// Field doc.\n\tF, G int\n}\n"})
	for _, tc := range []struct {
		args, want []string
	}{
		{[]string{"-k", "type,field"}, []string{
			"a.go:3-6  type T struct", "type T struct {", "\t// Field doc.", "\tF, G int", "}",
			"", "a.go:5  F int", "", "a.go:5  G int",
		}},
		{[]string{"--in", "T", "--doc"}, []string{
			"a.go:4-5  F int", "\t// Field doc.", "\tF, G int", "", "a.go:4-5  G int",
		}},
	} {
		out, stderr, code := run(t, root, append([]string{"--body"}, tc.args...)...)
		if code != 0 || stderr != "" {
			t.Fatalf("code=%d stderr=%q", code, stderr)
		}
		expectLines(t, out, tc.want...)
	}
}

func TestBodyCRLFOutsideWorkingDirectory(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\r\n// Doc.\r\nfunc A() {\r\n}"})
	path := filepath.Join(root, "a.go")
	out, stderr, code := run(t, t.TempDir(), path, "--doc", "--body")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "2-4  func A()", "// Doc.", "func A() {", "}")
}

func clipNotice(n int) string {
	noun := "lines"
	if n == 1 {
		noun = "line"
	}
	return fmt.Sprintf("zazat: lines cut at 1000 bytes; %d %s shown without full text; use PATH:LINE --body --no-limit for full lines\n", n, noun)
}

func TestBodyLongSourceLine(t *testing.T) {
	comment := "// " + strings.Repeat("a", 70_000)
	clipped := comment[:1000] + "[... 69003 bytes omitted (--no-limit)]"
	root := project(t, map[string]string{"a.go": "package p\n" + comment + "\nfunc A() {}\n"})
	for _, tc := range []struct {
		args         []string
		want, notice string
	}{
		{[]string{"--body"}, "a.go:2-3  func A()\n" + clipped + "\nfunc A() {}\n", clipNotice(1)},
		{[]string{"--numbered-body"}, "a.go:2-3  func A()\n2\t" + clipped + "\n3\tfunc A() {}\n", clipNotice(1)},
		{[]string{"--body", "--no-limit"}, "a.go:2-3  func A()\n" + comment + "\nfunc A() {}\n", ""},
	} {
		out, stderr, code := run(t, root, append(tc.args, "--doc")...)
		if code != 0 || stderr != tc.notice || out != tc.want {
			t.Errorf("%v: code=%d stderr=%q, got %d bytes, want %d", tc.args, code, stderr, len(out), len(tc.want))
		}
	}
	out, stderr, code := run(t, root, "--body", "--doc", "--json")
	var row struct {
		Body             string
		BodyBytesOmitted int `json:"body_bytes_omitted"`
	}
	if err := json.Unmarshal([]byte(out), &row); err != nil || code != 0 || stderr != clipNotice(1) ||
		row.Body != clipped+"\nfunc A() {}" || row.BodyBytesOmitted != 69003 {
		t.Errorf("json: %v %d %q %d", err, code, stderr, row.BodyBytesOmitted)
	}
	out, _, _ = run(t, root, "--body", "--doc", "--json", "--no-limit")
	if strings.Contains(out, "body_bytes_omitted") || !strings.Contains(out, comment+`\nfunc A() {}"`) {
		t.Error("json --no-limit body differs from source")
	}
}

func TestBodyLongLineCRLF(t *testing.T) {
	long := strings.Repeat("a", 1100)
	root := project(t, map[string]string{"a.go": "package p\r\nfunc A() {\r\n\t// " + long + "\r\n}\r\n"})
	out, stderr, code := run(t, root, "--body")
	if code != 0 || stderr != clipNotice(1) {
		t.Errorf("%d %q", code, stderr)
	}
	expectLines(t, out, "a.go:2-4  func A()", "func A() {", "\t// "+long[:996]+"[... 104 bytes omitted (--no-limit)]", "}")
}

func TestBodyLongLineInSharedRange(t *testing.T) {
	field := "\tF int // " + strings.Repeat("a", 1500)
	root := project(t, map[string]string{"a.go": "package p\ntype T struct {\n" + field + "\n}\n"})
	out, stderr, code := run(t, root, "-k", "type,field", "--body")
	if code != 0 || stderr != clipNotice(1) {
		t.Errorf("text: %d %q", code, stderr)
	}
	expectLines(t, out, "a.go:2-4  type T struct", "type T struct {", field[:1000]+"[... 510 bytes omitted (--no-limit)]", "}", "", "a.go:3  F int")
	_, stderr, _ = run(t, root, "-k", "type,field", "--body", "--json")
	if stderr != clipNotice(2) {
		t.Errorf("json: %q", stderr)
	}
}

func TestBodyLimit(t *testing.T) {
	large := "package p\nfunc Large() {\n" + strings.Repeat("\n", 999) + "}\nfunc Tail() {}\n"
	exact := "package p\nfunc Exact() {\n" + strings.Repeat("\n", 998) + "}\n"
	nested := "package p\ntype Nested struct {\n  Inside int\n" + strings.Repeat("\n", 996) +
		"  Across struct {\n    X int\n  }\n  After int\n}\n"
	root := project(t, map[string]string{"large.go": large, "exact.go": exact, "nested.go": nested})
	const notice = "zazat: bodies cut at 1000 lines; %d definitions shown without full body; narrow with PATH, --kind or --name, or use --no-limit\n"
	t.Run("unnumbered cut", func(t *testing.T) {
		out, stderr, code := run(t, root, "large.go", "--body")
		want := "2-1002  func Large()\nfunc Large() {\n" + strings.Repeat("\n", 999) + "\n1003  func Tail()\n"
		if code != 0 || stderr != fmt.Sprintf(notice, 2) || out != want {
			t.Errorf("code=%d stderr=%q, output matches=%t", code, stderr, out == want)
		}
	})
	for _, tc := range []struct {
		name           string
		args           []string
		numbered       int
		ending, notice string
	}{
		{"exact", []string{"exact.go"}, 1000, "\n1001\t}\n", ""},
		{"cut", []string{"large.go"}, 1000, "\n1001\t\n\n1003  func Tail()\n", fmt.Sprintf(notice, 2)},
		{"nested cut", []string{"nested.go", "-k", "type,field", "--no-signature"}, 1000,
			"\n1001\t    X int\n\n3  field  Nested.Inside\n\n1000-1002  field  Nested.Across\n\n1003  field  Nested.After\n",
			fmt.Sprintf(notice, 3)},
		{"unlimited", []string{"large.go", "--no-limit"}, 1002, "\n1002\t}\n\n1003  func Tail()\n1003\tfunc Tail() {}\n", ""},
		{"definition limit", []string{"large.go", "--limit", "1", "-k", "function"}, 1000, "\n1001\t\n",
			"zazat: showing 1 of 2 definitions (1 omitted); narrow with PATH, --kind or --name, raise with --limit N, or use --no-limit\n" + fmt.Sprintf(notice, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := run(t, root, append([]string{"--numbered-body"}, tc.args...)...)
			if code != 0 || stderr != tc.notice {
				t.Fatalf("code=%d stderr=%q, want %q", code, stderr, tc.notice)
			}
			if got := strings.Count(out, "\t"); got != tc.numbered || !strings.HasSuffix(out, tc.ending) {
				t.Errorf("got %d numbered lines, want %d and suffix %q", got, tc.numbered, tc.ending)
			}
		})
	}
}

func TestGoContainerOutput(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\ntype Reader interface { Read() }\ntype User struct { Name string }\nfunc (u User) Run() {}\n"})
	for _, tc := range []struct {
		name       string
		args, want []string
	}{
		{"interface", []string{"-k", "method"}, []string{"a.go:2  [Reader] Read()", "a.go:4  func (u User) Run()"}},
		{"field", []string{"-k", "field"}, []string{"a.go:3  [User] Name string"}},
		{"method filtered", []string{"-k", "method", "--in", "User"}, []string{"a.go:4  func (u User) Run()"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err, code := run(t, root, tc.args...)
			if code != 0 || err != "" {
				t.Fatalf("code=%d stderr=%q", code, err)
			}
			expectLines(t, out, tc.want...)
		})
	}
}

func TestFilters(t *testing.T) {
	root := project(t, map[string]string{"user.go": userSrc})
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"kind repeated", []string{"-k", "constant", "-k", "variable"}, []string{"user.go:18  constant  MaxUsers", "user.go:20  variable  registry"}},
		{"kind comma", []string{"--kind", "constant,variable"}, []string{"user.go:18  constant  MaxUsers", "user.go:20  variable  registry"}},
		{"name substring", []string{"--name", "ame$", "-k", "method"}, []string{"user.go:12  method  User.Rename", "user.go:16  method  Admin.Rename"}},
		{"name case sensitive", []string{"--name", "^user"}, nil},
		{"name ignore case", []string{"--name", "^user", "-i", "-k", "type"}, []string{"user.go:3-6  type  User"}},
		{"qualified", []string{"-Q", `^Admin\.`}, []string{"user.go:16  method  Admin.Rename"}},
		{"qualified ignore case", []string{"-Q", `^admin\.r`, "-i"}, []string{"user.go:16  method  Admin.Rename"}},
		{"in exact", []string{"--in", "User"}, []string{"user.go:4  field  User.Name", "user.go:5  field  User.age", "user.go:12  method  User.Rename", "user.go:14  method  User.id"}},
		{"in is case sensitive even with -i", []string{"--in", "user", "-i"}, nil},
		{"exported", []string{"--exported", "--in", "User"}, []string{"user.go:4  field  User.Name", "user.go:12  method  User.Rename"}},
		{"combined", []string{"-k", "method", "--in", "User", "--name", "^id$"}, []string{"user.go:14  method  User.id"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stdout, stderr, code := run(t, root, append([]string{"--no-signature"}, c.args...)...)
			wantCode, wantErr := 0, ""
			if c.want == nil {
				wantCode, wantErr = 1, noDefinitionsNotice+"\n"
			}
			if c.name == "name substring" {
				wantErr = "zazat: Rename is defined in 2 containers: Admin, User; add --in TYPE to pick one\n"
			}
			if code != wantCode || stderr != wantErr {
				t.Errorf("code=%d stderr=%q", code, stderr)
			}
			expectLines(t, stdout, c.want...)
		})
	}
}

func TestKindValidation(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A() {}\n"})
	_, stderr, code := run(t, root, "-k", "function,bogus")
	if code != 2 || !strings.Contains(stderr, "bogus") || !strings.Contains(stderr, "function, method, type, field, constant, variable, heading") {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
	for _, k := range []string{"function", "method", "type", "field", "constant", "variable", "heading"} {
		if _, stderr, code := run(t, root, "-k", k); code == 2 {
			t.Errorf("kind %s rejected: %s", k, stderr)
		}
	}
}

func TestFieldSelectionAcrossLanguages(t *testing.T) {
	for _, fixture := range []struct {
		name, source string
		fields       []string
	}{
		{"user.go", "package p\ntype User struct { Name string }\nfunc (User) Rename() {}\n", []string{"User.Name"}},
		{"user.py", "class User:\n    name = ''\n    def Rename(self): pass\n", []string{"User.name"}},
		{"user.ts", "class User {\n  name: string;\n  constructor(public id: number) {}\n  Rename() {}\n}\ninterface Info { title: string; }\n", []string{"User.name", "User.id", "Info.title"}},
		{"user.js", "class User {\n  name;\n  Rename() {}\n}\n", []string{"User.name"}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			root := project(t, map[string]string{fixture.name: fixture.source})
			for _, tc := range []struct {
				name       string
				args       []string
				wantFields bool
				wantType   bool
				wantMethod bool
				inUser     bool
			}{
				{"default", nil, false, true, true, false},
				{"field", []string{"-k", "field"}, true, false, false, false},
				{"type and field", []string{"-k", "type,field"}, true, true, false, false},
				{"in", []string{"--in", "User"}, true, false, true, true},
				{"in method", []string{"--in", "User", "-k", "method"}, false, false, true, true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					out, stderr, code := run(t, root, append([]string{"--no-signature"}, tc.args...)...)
					if code != 0 || stderr != "" {
						t.Fatalf("code=%d stderr=%q", code, stderr)
					}
					for _, field := range fixture.fields {
						want := tc.wantFields && (!tc.inUser || strings.HasPrefix(field, "User."))
						if got := strings.Contains(out, "  field  "+field+"\n"); got != want {
							t.Errorf("field %s: got %t, want %t; output: %s", field, got, want, out)
						}
					}
					if got := strings.Contains(out, "  type  User\n"); got != tc.wantType {
						t.Errorf("type: got %t, want %t; output: %s", got, tc.wantType, out)
					}
					if got := strings.Contains(out, "  method  User.Rename\n"); got != tc.wantMethod {
						t.Errorf("method: got %t, want %t; output: %s", got, tc.wantMethod, out)
					}
				})
			}
		})
	}
}

func TestInvalidRegexp(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A() {}\n"})
	for _, args := range [][]string{{"--name", "("}, {"-Q", "[a"}} {
		stdout, stderr, code := run(t, root, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "invalid regexp") {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString("package a\n")
	for i := range 5 {
		fmt.Fprintf(&b, "func F%d() {}\n", i)
	}
	root := project(t, map[string]string{"a.go": b.String()})

	stdout, stderr, code := run(t, root, "--no-signature", "--limit", "2")
	if code != 0 {
		t.Errorf("code = %d", code)
	}
	expectLines(t, stdout, "a.go:2  function  F0", "a.go:3  function  F1")
	if want := "showing 2 of 5 definitions (3 omitted)"; !strings.Contains(stderr, want) ||
		!strings.Contains(stderr, "PATH") || !strings.Contains(stderr, "--kind") || !strings.Contains(stderr, "--name") || !strings.Contains(stderr, "-k field") ||
		strings.Count(stderr, "\n") != 1 {
		t.Errorf("notice = %q", stderr)
	}

	stdout, stderr, _ = run(t, root, "--no-signature", "--no-limit")
	if len(lines(stdout)) != 5 || stderr != "" {
		t.Errorf("no-limit: %d lines, stderr=%q", len(lines(stdout)), stderr)
	}
	stdout, stderr, _ = run(t, root, "--no-signature", "--limit", "5")
	if len(lines(stdout)) != 5 || stderr != "" {
		t.Errorf("limit == count: %d lines, stderr=%q", len(lines(stdout)), stderr)
	}
}

func TestLimitNoticeWithFilters(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\ntype User struct { Name string; Age int }\nfunc (User) A() {}\nfunc (User) B() {}\n"})
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"kind", []string{"-k", "field"}},
		{"in", []string{"--in", "User"}},
		{"both", []string{"--in", "User", "-k", "method"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, stderr, code := run(t, root, append(tc.args, "--limit", "1")...)
			if code != 0 || !strings.HasSuffix(stderr, "; narrow with PATH, --kind or --name, raise with --limit N, or use --no-limit\n") || strings.Count(stderr, "\n") != 1 {
				t.Errorf("code=%d notice=%q", code, stderr)
			}
		})
	}
}

func TestDefaultLimitIs200(t *testing.T) {
	var b strings.Builder
	b.WriteString("package a\n")
	for i := range 250 {
		fmt.Fprintf(&b, "func F%03d() {}\n", i)
	}
	root := project(t, map[string]string{"a.go": b.String()})
	stdout, stderr, _ := run(t, root)
	if len(lines(stdout)) != 200 || !strings.Contains(stderr, "50 omitted") {
		t.Errorf("lines=%d stderr=%q", len(lines(stdout)), stderr)
	}
}

func TestLimitErrors(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A() {}\n"})
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--limit", "0"}, "--no-limit"},
		{[]string{"--limit", "-3"}, "1 or more"},
		{[]string{"--limit", "5", "--no-limit"}, "cannot be used together"},
		{[]string{"--no-limit", "--limit", "200"}, "cannot be used together"},
	}
	for _, c := range cases {
		stdout, stderr, code := run(t, root, c.args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", c.args, code, stdout, stderr)
		}
	}
	if _, _, code := run(t, root, "--limit", "0", "--help"); code != 0 {
		t.Errorf("help should win over limit validation: code=%d", code)
	}
}

func TestPathErrors(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A() {}\n", "notes.txt": ""})
	stdout, stderr, code := run(t, root, "a.go", "missing")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "missing") || !strings.Contains(stderr, "--name") {
		t.Errorf("missing: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	stdout, stderr, code = run(t, root, "a.go", "notes.txt")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "notes.txt") || !strings.Contains(stderr, "unsupported") {
		t.Errorf("unsupported: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	stdout, _, code = run(t, root, ".")
	if code != 0 || len(lines(stdout)) != 1 {
		t.Errorf("directory walk skips unsupported files: code=%d stdout=%q", code, stdout)
	}
}

func TestNoMatchExitCode(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A() {}\n"})
	stdout, stderr, code := run(t, root, "--name", "nothing")
	if code != 1 || stdout != "" || stderr != noDefinitionsNotice+"\n" {
		t.Errorf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	stdout, stderr, code = run(t, project(t, nil), ".", "--json")
	if code != 1 || stdout != "" || stderr != noDefinitionsNotice+"\n" {
		t.Errorf("empty dir: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestPathsRelativeToCwd(t *testing.T) {
	root := project(t, map[string]string{
		"proj/a.go":  "package a\nfunc A() {}\n",
		"other/b.go": "package b\nfunc B() {}\n",
	})
	cwd := filepath.Join(root, "proj")
	stdout, _, _ := run(t, cwd, "--no-signature", ".", "../other", "a.go")
	expectLines(t, stdout, filepath.ToSlash(filepath.Join(root, "other", "b.go"))+":2  function  B", "a.go:2  function  A")
}

func TestDisplayPath(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "proj")
	for _, c := range []struct{ abs, want string }{
		{filepath.Join(cwd, "a.go"), "a.go"},
		{filepath.Join(cwd, "sub", "a.go"), "sub/a.go"},
		{cwd, "."},
		{root, root},
		{filepath.Join(root, "other", "b.go"), filepath.Join(root, "other", "b.go")},
		{filepath.Join(root, "proj2", "b.go"), filepath.Join(root, "proj2", "b.go")},
		{filepath.Join(cwd, "..x", "c.go"), "..x/c.go"},
	} {
		if got := displayPath(cwd, c.abs); got != filepath.ToSlash(c.want) {
			t.Errorf("displayPath(%q) = %q, want %q", c.abs, got, c.want)
		}
	}
}

func TestPathsOutsideCwdAreAbsolute(t *testing.T) {
	root := project(t, map[string]string{
		"proj/a.go":       "package a\nfunc A() {}\n",
		"proj/sub/s.go":   "package a\nfunc S() {}\n",
		"other/b.go":      "package b\nfunc B() {}\n",
		"other/deep/c.go": "package b\nfunc C() {}\n",
	})
	cwd := filepath.Join(root, "proj")
	abs := func(p string) string { return filepath.ToSlash(filepath.Join(root, p)) }

	stdout, _, _ := run(t, cwd, "--no-signature", abs("other"))
	expectLines(t, stdout, abs("other/b.go")+":2  function  B", abs("other/deep/c.go")+":2  function  C")

	stdout, _, _ = run(t, cwd, "--no-signature", cwd)
	expectLines(t, stdout, "a.go:2  function  A", "sub/s.go:2  function  S")

	stdout, _, _ = run(t, cwd, "--no-signature", ".")
	expectLines(t, stdout, "a.go:2  function  A", "sub/s.go:2  function  S")

	stdout, _, _ = run(t, cwd, "--no-signature", "sub", abs("other/b.go"), "a.go")
	expectLines(t, stdout, abs("other/b.go")+":2  function  B", "a.go:2  function  A", "sub/s.go:2  function  S")
}

func TestSymlinkArgument(t *testing.T) {
	root := project(t, map[string]string{
		"proj/a.go":  "package a\nfunc A() {}\n",
		"other/b.go": "package b\nfunc B() {}\n",
	})
	cwd := filepath.Join(root, "proj")
	if err := os.Symlink(filepath.Join(root, "other"), filepath.Join(cwd, "link")); err != nil {
		t.Skip("symlink unsupported:", err)
	}
	stdout, _, _ := run(t, cwd, "--no-signature", "link")
	expectLines(t, stdout, "link/b.go:2  function  B")

	outside := t.TempDir()
	if err := os.Symlink(filepath.Join(root, "other", "b.go"), filepath.Join(outside, "ln.go")); err != nil {
		t.Skip("symlink unsupported:", err)
	}
	stdout, _, _ = run(t, cwd, "--no-signature", filepath.Join(outside, "ln.go"))
	expectLines(t, stdout, "2  function  B")
}

func TestGitignoreHiddenAndExplicit(t *testing.T) {
	root := project(t, map[string]string{
		".gitignore":    "gen.go\n",
		"gen.go":        "package a\nfunc Gen() {}\n",
		".hidden.go":    "package a\nfunc Hidden() {}\n",
		"main.go":       "package a\nfunc Main() {}\n",
		".git/HEAD":     "",
		".dot/inner.go": "package a\nfunc Inner() {}\n",
	})
	stdout, _, _ := run(t, root, "--no-signature")
	expectLines(t, stdout, "main.go:2  function  Main")
	stdout, _, _ = run(t, root, "--no-signature", "gen.go", ".hidden.go")
	expectLines(t, stdout, ".hidden.go:2  function  Hidden", "gen.go:2  function  Gen")
}

func TestSyntaxErrorWarning(t *testing.T) {
	good := "package a\nfunc Good() {}\n"
	bad := "package a\n\nfunc Before() {}\n\nfunc Broken( {\n"
	root := project(t, map[string]string{"good.go": good, "bad.go": bad})
	stdout, stderr, code := run(t, root, "--no-signature")
	if code != 0 {
		t.Errorf("code = %d", code)
	}
	if !strings.Contains(stdout, "bad.go:3  function  Before") || !strings.Contains(stdout, "good.go:2  function  Good") {
		t.Errorf("stdout = %q", stdout)
	}
	if want := "zazat: warning: syntax errors in 1 file; results may be incomplete: bad.go\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}

	files := map[string]string{"ok.go": good}
	for _, n := range []string{"e5", "e1", "e4", "e2", "e3"} {
		files[n+".go"] = bad
	}
	root = project(t, files)
	_, stderr, code = run(t, root, "--no-signature")
	want := "zazat: warning: syntax errors in 5 files; results may be incomplete: e1.go, e2.go, e3.go (+2 more)\n"
	if code != 0 || stderr != want {
		t.Errorf("code=%d stderr=%q, want %q", code, stderr, want)
	}
}

func TestSyntaxErrorWarningMixedPaths(t *testing.T) {
	bad := "package a\nfunc Before() {}\nfunc Broken( {\n"
	root := project(t, map[string]string{"proj/bad.go": bad, "other/bad.go": bad})
	cwd := filepath.Join(root, "proj")
	outside := filepath.ToSlash(filepath.Join(root, "other", "bad.go"))
	_, stderr, code := run(t, cwd, "bad.go", "../other/bad.go")
	want := "zazat: warning: syntax errors in 2 files; results may be incomplete: " + outside + ", bad.go\n"
	if code != 0 || stderr != want {
		t.Errorf("code=%d stderr=%q, want %q", code, stderr, want)
	}
}

func TestRejectedArgumentPaths(t *testing.T) {
	root := project(t, map[string]string{"proj/notes.txt": "", "other/notes.txt": ""})
	cwd := filepath.Join(root, "proj")
	for _, tc := range []struct {
		arg, want string
	}{
		{"../missing.go", filepath.Join(root, "missing.go")},
		{"../proj/missing.go", "missing.go"},
		{filepath.Join(cwd, "missing.go"), "missing.go"},
		{filepath.Join(root, "missing.go"), filepath.Join(root, "missing.go")},
		{"../proj/notes.txt", "notes.txt"},
		{"../other/notes.txt", filepath.Join(root, "other", "notes.txt")},
	} {
		t.Run(tc.arg, func(t *testing.T) {
			stdout, stderr, code := run(t, cwd, tc.arg)
			if code != 2 || stdout != "" || !strings.Contains(stderr, "zazat: "+filepath.ToSlash(tc.want)+":") {
				t.Errorf("code=%d stdout=%q stderr=%q, want path %q", code, stdout, stderr, tc.want)
			}
		})
	}
}

func TestIOErrorPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod cannot deny read access on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	root := project(t, map[string]string{
		"proj/locked.go": "package a\n", "proj/locked-dir/a.go": "package a\n",
		"other/locked.go": "package a\n", "other/locked-dir/a.go": "package a\n",
	})
	for _, name := range []string{"proj/locked.go", "proj/locked-dir", "other/locked.go", "other/locked-dir"} {
		path := filepath.Join(root, name)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
	}
	cwd := filepath.Join(root, "proj")
	_, stderr, code := run(t, cwd, ".", "../other")
	for _, name := range []string{"locked.go", "locked-dir", filepath.ToSlash(filepath.Join(root, "other", "locked.go")), filepath.ToSlash(filepath.Join(root, "other", "locked-dir"))} {
		if !strings.Contains(stderr, " "+name+":") {
			t.Errorf("stderr lacks path %q: %q", name, stderr)
		}
	}
	if code != 2 || strings.Contains(stderr, filepath.ToSlash(filepath.Join(cwd, "locked"))) {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
}

func TestDisplayWrappedPathError(t *testing.T) {
	cwd := t.TempDir()
	path := filepath.Join(cwd, "locked.go")
	pathErr := &os.PathError{Op: "open", Path: path, Err: os.ErrPermission}
	err := fmt.Errorf("extractor: %w", pathErr)
	want := "extractor: open locked.go: " + os.ErrPermission.Error()
	if got := displayError(cwd, err); got != want {
		t.Errorf("displayError() = %q, want %q", got, want)
	}
	if pathErr.Path != path {
		t.Errorf("original path changed to %q", pathErr.Path)
	}
}

func TestSyntaxErrorOnlyFileStillExitsByOutput(t *testing.T) {
	root := project(t, map[string]string{"bad.go": "package a\nfunc Broken( {\n"})
	_, stderr, code := run(t, root)
	if code != 0 && code != 1 {
		t.Errorf("syntax error must not force exit 2: code=%d", code)
	}
	if !strings.Contains(stderr, "warning: syntax errors") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestUnreadableFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod cannot deny read access on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	root := project(t, map[string]string{"ok.go": "package a\nfunc Ok() {}\n", "locked.go": "package a\nfunc Locked() {}\n"})
	if err := os.Chmod(filepath.Join(root, "locked.go"), 0); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := run(t, root, "--no-signature")
	expectLines(t, stdout, "ok.go:2  function  Ok")
	if code != 2 || !strings.Contains(stderr, "locked.go") {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
}

func TestHelp(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		stdout, stderr, code := run(t, t.TempDir(), flag)
		if code != 0 || stderr != "" {
			t.Errorf("%s: code=%d stderr=%q", flag, code, stderr)
		}
		for _, want := range []string{"--no-limit", "--limit", "--no-ignore        do not apply .gitignore or .git/info/exclude", "--include-minified also parse minified JavaScript and TypeScript (lines averaging 1000+ bytes)\n                         explicitly named files bypass this minified check", "skipping hidden entries, symlinks, .gitignore matches (--no-ignore disables) and minified JavaScript and TypeScript; name a symlink as PATH to follow it.", "glob matched against paths relative to each PATH", "an unreadable file or directory met during a walk exits 2", "--kind", "-k field", "--name", "-Q, --qualified", "--in", "exact container type, e.g. User or Outer.Inner; shows all kinds unless -k is set", "--long", "--no-signature", "--doc", "-i, --ignore-case", "--exported", "--lang", "--grep REGEX", "lines outside every listed definition are not printed", "(10 lines per definition, 1000 lines max, 1000 bytes per line;", "(default 200; 50 with --grep)", "make --name, -Q, --sig and --grep case-insensitive", `zazat src/ --grep 'ctx\.Done'               definitions using ctx.Done, with matching lines`, "Container is omitted if absent, already printed, or known from --in or the signature.", "Definitions inside function bodies are omitted: they cannot be referenced by name from outside.", "Examples:"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("%s: help lacks %q", flag, want)
			}
		}
		bodyHelp := "\n      --body             print each definition's source below its line (1000 lines max, 1000 bytes per line)\n" +
			"      --numbered-body    print each definition's source with line numbers (implies --body)\n"
		if !strings.Contains(stdout, bodyHelp) {
			t.Errorf("%s: help lacks adjacent body options", flag)
		}
	}
}

func TestUnknownFlagsAndNoShortForms(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc A() {}\n"})
	for _, args := range [][]string{{"--bogus"}, {"-s"}, {"-b"}, {"-d"}, {"--signature"}, {"-n", "x"}, {"-m"}, {"-v"}, {"--line-numbers"}} {
		stdout, stderr, code := run(t, root, args...)
		if code != 2 || stdout != "" || stderr == "" {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestDeterministicAcrossWorkers(t *testing.T) {
	files := map[string]string{}
	for i := range 60 {
		files[fmt.Sprintf("d%02d/f%02d.go", i%7, i)] = fmt.Sprintf("package p\nfunc A%d() {}\ntype T%d struct{ X int }\n", i, i)
	}
	root := project(t, files)
	first, _, _ := run(t, root, "--no-limit")
	for range 5 {
		again, _, _ := run(t, root, "--no-limit")
		if again != first {
			t.Fatalf("output differs between runs")
		}
	}
	ls := lines(first)
	for i := 1; i < len(ls); i++ {
		if pathOf(ls[i]) < pathOf(ls[i-1]) {
			t.Fatalf("not sorted by path: %q before %q", ls[i-1], ls[i])
		}
	}
}

func pathOf(line string) string { return line[:strings.Index(line, ":")] }

var mixedFiles = map[string]string{
	"a.go":      "package a\nfunc GoFunc() {}\n",
	"b.py":      "def py_func(): pass\n",
	"c.pyi":     "def stub_func() -> None: ...\n",
	"d.ts":      "const cast = <number>value;\nexport function tsFunc() {}\n",
	"e.tsx":     "export const View = () => <div />;\n",
	"f.mts":     "export function mtsFunc() {}\n",
	"g.cts":     "export function ctsFunc() {}\n",
	"h.js":      "function jsFunc() {}\n",
	"i.jsx":     "const Comp = () => <p />;\n",
	"j.mjs":     "export function mjsFunc() {}\n",
	"k.cjs":     "function cjsFunc() {}\n",
	"notes.rb":  "def ruby; end\n",
	"README.md": "# title\n",
}

func TestMixedLanguages(t *testing.T) {
	root := project(t, mixedFiles)
	stdout, stderr, code := run(t, root, "--no-signature")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, stdout,
		"README.md:1  heading  title",
		"a.go:2  function  GoFunc",
		"b.py:1  function  py_func",
		"c.pyi:1  function  stub_func",
		"d.ts:1  constant  cast",
		"d.ts:2  function  tsFunc",
		"e.tsx:1  function  View",
		"f.mts:1  function  mtsFunc",
		"g.cts:1  function  ctsFunc",
		"h.js:1  function  jsFunc",
		"i.jsx:1  function  Comp",
		"j.mjs:1  function  mjsFunc",
		"k.cjs:1  function  cjsFunc",
	)
}

func TestLangFilter(t *testing.T) {
	root := project(t, mixedFiles)
	goOnly := []string{"a.go:2  function  GoFunc"}
	python := []string{"b.py:1  function  py_func", "c.pyi:1  function  stub_func"}
	typescript := []string{"d.ts:1  constant  cast", "d.ts:2  function  tsFunc", "e.tsx:1  function  View", "f.mts:1  function  mtsFunc", "g.cts:1  function  ctsFunc"}
	javascript := []string{"h.js:1  function  jsFunc", "i.jsx:1  function  Comp", "j.mjs:1  function  mjsFunc", "k.cjs:1  function  cjsFunc"}
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"--lang", "go"}, goOnly},
		{[]string{"--lang", "python"}, python},
		{[]string{"--lang", "py"}, python},
		{[]string{"--lang", "typescript"}, typescript},
		{[]string{"--lang", "ts"}, typescript},
		{[]string{"--lang", "javascript"}, javascript},
		{[]string{"--lang", "js"}, javascript},
		{[]string{"--lang", "go,py"}, append(append([]string{}, goOnly...), python...)},
		{[]string{"--lang", "js", "--lang", "go"}, append(append([]string{}, goOnly...), javascript...)},
	}
	for _, c := range cases {
		stdout, stderr, code := run(t, root, append([]string{"--no-signature"}, c.args...)...)
		if code != 0 || stderr != "" {
			t.Errorf("%v: code=%d stderr=%q", c.args, code, stderr)
		}
		expectLines(t, stdout, c.want...)
	}
}

func TestLangValidation(t *testing.T) {
	root := project(t, mixedFiles)
	for _, v := range []string{"rust", "go,ruby", "Go", ""} {
		stdout, stderr, code := run(t, root, "--lang", v)
		want := "(valid: go, python (py), typescript (ts), javascript (js), markdown (md))"
		if code != 2 || stdout != "" || !strings.Contains(stderr, "invalid language") || !strings.Contains(stderr, want) {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", v, code, stdout, stderr)
		}
	}
}

func TestExplicitFileOfUnselectedLanguageIsSkipped(t *testing.T) {
	root := project(t, mixedFiles)
	stdout, stderr, code := run(t, root, "--no-signature", "--lang", "go", "b.py", "a.go")
	if code != 0 || stderr != "" {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, stdout, "a.go:2  function  GoFunc")
	stdout, stderr, code = run(t, root, "--no-signature", "--lang", "go", "b.py")
	if code != 1 || stdout != "" || stderr != noDefinitionsNotice+"\n" {
		t.Errorf("only unselected: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestUnsupportedExplicitFile(t *testing.T) {
	root := project(t, mixedFiles)
	for _, f := range []string{"notes.rb"} {
		stdout, stderr, code := run(t, root, "--lang", "go", f)
		if code != 2 || stdout != "" || !strings.Contains(stderr, f+": unsupported file type") {
			t.Errorf("%s: code=%d stdout=%q stderr=%q", f, code, stdout, stderr)
		}
	}
}

func TestSyntaxErrorWarningAcrossLanguages(t *testing.T) {
	root := project(t, map[string]string{
		"ok.py":  "def ok(): pass\n",
		"bad.py": "def before(): pass\n\ndef broken(:\n",
		"bad.ts": "function before() {}\n\nfunction broken( {\n",
		"jsx.ts": "const v = () => <div />;\n",
	})
	stdout, stderr, code := run(t, root, "--no-signature")
	if code != 0 {
		t.Errorf("code = %d", code)
	}
	for _, want := range []string{"bad.py:1  function  before", "bad.ts:1  function  before", "ok.py:1  function  ok"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q: %q", want, stdout)
		}
	}
	if want := "zazat: warning: syntax errors in 3 files; results may be incomplete: bad.py, bad.ts, jsx.ts\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

func TestLanguageTableMatchesExtractors(t *testing.T) {
	snippets := map[string]string{
		"go":         "package a\nfunc F() {}\n",
		"python":     "def f(): pass\n",
		"typescript": "function f() {}\n",
		"javascript": "function f() {}\n",
		"markdown":   "# Heading\n",
	}
	seen := map[string]bool{}
	for _, l := range languages {
		for _, ext := range l.exts {
			if seen[ext] {
				t.Errorf("extension %s listed twice", ext)
			}
			seen[ext] = true
		}
		if _, err := parseLanguage(l.name); err != nil {
			t.Errorf("%s: %v", l.name, err)
		}
		ex := l.new()
		defs, err := ex.Extract("x"+l.exts[0], []byte(snippets[l.name]))
		if err != nil || len(defs) != 1 || defs[0].Language != l.name {
			t.Errorf("%v: defs=%+v err=%v", l.exts, defs, err)
		}
	}
	for alias, target := range languageAliases {
		if got, err := parseLanguage(alias); err != nil || got != target {
			t.Errorf("alias %s = %q, %v", alias, got, err)
		}
	}
}

func TestPythonDocstringBodies(t *testing.T) {
	src := "class C:\r\n    \"\"\"Class.\r\n    Details.\r\n    \"\"\"\r\n    def method(self):\r\n        \"\"\"Method.\r\n        Details.\r\n        \"\"\"\r\n"
	root := project(t, map[string]string{"a.pyi": src})
	out, stderr, code := run(t, root, "--body")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "a.pyi:1-8  class C", "class C:", "    \"\"\"Class.", "    ... docstring lines 3-4 omitted (--doc)", "    def method(self):", "        \"\"\"Method.", "        ... docstring lines 7-8 omitted (--doc)", "", "a.pyi:5-8  def method(self)")
	out, stderr, code = run(t, root, "--numbered-body")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "a.pyi:1-8  class C", "1\tclass C:", "2\t    \"\"\"Class.", "\t    ... docstring lines 3-4 omitted (--doc)", "5\t    def method(self):", "6\t        \"\"\"Method.", "\t        ... docstring lines 7-8 omitted (--doc)", "", "a.pyi:5-8  def method(self)")
	out, stderr, code = run(t, root, "--body", "--doc")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "a.pyi:1-8  class C", "class C:", "    \"\"\"Class.", "    Details.", "    \"\"\"", "    def method(self):", "        \"\"\"Method.", "        Details.", "        \"\"\"", "", "a.pyi:5-8  def method(self)")
}

func TestPythonDocstringBodyLimit(t *testing.T) {
	root := project(t, map[string]string{
		"long.py":   "def f():\n    \"\"\"Summary.\n" + strings.Repeat("    detail\n", 1100) + "    \"\"\"\n    pass\n",
		"marker.py": "def f():\n" + strings.Repeat("    pass\n", 996) + "    def local():\n        \"\"\"Summary.\n        detail\n        \"\"\"\n    pass\n",
		"cut.py":    "def f():\n" + strings.Repeat("    pass\n", 998) + "    def local():\n        \"\"\"Summary.\n        detail\n        \"\"\"\n",
	})
	out, stderr, code := run(t, root, "long.py", "--body")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "1-1104  def f()", "def f():", "    \"\"\"Summary.", "    ... docstring lines 3-1103 omitted (--doc)", "    pass")
	out, stderr, code = run(t, root, "marker.py", "--numbered-body")
	if code != 0 || !strings.Contains(stderr, "1 definitions shown without full body") || !strings.HasSuffix(out, "\n\t        ... docstring lines 1000-1001 omitted (--doc)\n") {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	out, stderr, code = run(t, root, "cut.py", "--numbered-body")
	if code != 0 || !strings.Contains(stderr, "1 definitions shown without full body") || !strings.HasSuffix(out, "\n1000\t    def local():\n") {
		t.Fatalf("code=%d stderr=%q suffix=%q", code, stderr, out[len(out)-60:])
	}
}

func TestBodyLimitPreservesPreviousRange(t *testing.T) {
	src := "class A:\n" + strings.Repeat("    pass\n", 988) + "    class D:\n" + strings.Repeat("        pass\n", 4) + "        def e(self):\n            pass\n" + strings.Repeat("        pass\n", 14)
	root := project(t, map[string]string{"a.py": src})
	out, stderr, code := run(t, root, "-k", "type,method", "--body")
	want := "zazat: bodies cut at 1000 lines; 2 definitions shown without full body; narrow with PATH, --kind or --name, or use --no-limit\n"
	if code != 0 || stderr != want || !strings.HasSuffix(out, "\na.py:990-1010  class D\n\na.py:995-996  def e(self)\n") {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
}

func TestContinuedDocstringBody(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def f():\n    \"\"\"\\\r\n    Summary.\r\n    Details.\r\n    \"\"\"\r\n"})
	out, stderr, code := run(t, root, "--body")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "a.py:1-5  def f()", "def f():", "    \"\"\"\\", "    Summary.", "    ... docstring lines 4-5 omitted (--doc)")
}

func TestLineSelectionAndJSON(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\n// T docs\ntype T struct {\n X int\n}\nfunc (t T) M() {\n println(1)\n}\n"})
	for _, tc := range []struct {
		args     []string
		contains string
		code     int
	}{
		{[]string{"a.go:4"}, "type T", 0},
		{[]string{"a.go:7", "-k", "type"}, "no enclosing definition", 1},
		{[]string{"a.go:7:5: text", "--json", "--body", "--sig", "M"}, `"body":"func (t T) M() {\n println(1)\n}"`, 0},
		{[]string{"a.go:99"}, "line out of range", 2},
		{[]string{"-k", ""}, `invalid kind ""`, 2},
	} {
		out, err, code := run(t, root, tc.args...)
		if code != tc.code || !strings.Contains(out+err, tc.contains) {
			t.Errorf("%v: code=%d output=%q error=%q", tc.args, code, out, err)
		}
	}
}

func TestVersion(t *testing.T) {
	for _, tc := range []struct {
		injected string
		info     *debug.BuildInfo
		ok       bool
		want     string
	}{
		{"v1", &debug.BuildInfo{Main: debug.Module{Version: "v2"}}, true, "v1"},
		{"", &debug.BuildInfo{Main: debug.Module{Version: "v2"}}, true, "v2"},
		{"", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "(devel)"},
		{"", nil, false, "(devel)"},
		{"", &debug.BuildInfo{Main: debug.Module{Version: "v1"}}, false, "(devel)"},
		{"", &debug.BuildInfo{}, true, "(devel)"},
	} {
		if got := resolveVersion(tc.injected, tc.info, tc.ok); got != tc.want {
			t.Errorf("got %q want %q", got, tc.want)
		}
	}
	root := t.TempDir()
	out, errout, code := run(t, root, "--version", "--limit=0")
	if code != 0 || errout != "" || !strings.HasPrefix(out, "zazat ") {
		t.Fatalf("%q %q %d", out, errout, code)
	}
	out, _, code = run(t, root, "--version", "--help")
	if code != 0 || !strings.Contains(out, "Usage:") {
		t.Fatal(out, code)
	}
	_, _, code = run(t, root, "-v")
	if code != 2 {
		t.Fatal(code)
	}
	out, errout, code = run(t, root, "--version")
	if code != 0 || errout != "" || !strings.HasPrefix(out, "zazat ") || len(lines(out)) != 1 || !strings.HasSuffix(out, "\n") {
		t.Fatal(out, errout, code)
	}
}

func TestScanDisplayOrder(t *testing.T) {
	root := project(t, map[string]string{
		"a.go":   "package p\nfunc A() {}\n",
		"a/x.go": "package p\nfunc X() {}\n",
		"b.go":   "package p\nfunc B() {}\nfunc C() {}\n",
		"z.go":   "package p\nfunc Z() {}\n",
	})
	out, stderr, code := run(t, root, "b.go:3", "b.go:2", ".", "a")
	want := "a.go:2  func A()\na/x.go:2  func X()\nb.go:2  func B()\nb.go:3  func C()\nz.go:2  func Z()\n"
	if out != want || stderr != "" || code != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out, stderr)
	}
}

func TestBodyBudgetAcrossFiles(t *testing.T) {
	root := project(t, map[string]string{
		"a.go": "package p\nfunc A() {\n" + strings.Repeat("\n", defaultBodyLimit-2) + "}\n",
		"b.go": "package p\nfunc B() {}\n",
	})
	out, stderr, code := run(t, root, "--numbered-body")
	if code != 0 || !strings.Contains(stderr, "bodies cut at 1000 lines; 1 definitions") ||
		strings.Count(out, "\t") != defaultBodyLimit || !strings.HasSuffix(out, "1001\t}\n\nb.go:2  func B()\n") {
		t.Fatalf("code=%d, numbered lines=%d, output ends with %q, stderr=%q",
			code, strings.Count(out, "\t"), out[max(0, len(out)-60):], stderr)
	}
}

func TestGrepBudgetAcrossFiles(t *testing.T) {
	var source strings.Builder
	source.WriteString("package p\n")
	for i := range defaultBodyLimit / defaultMatchLimit {
		fmt.Fprintf(&source, "func F%d() {\n%s}\n", i, strings.Repeat("// hit\n", defaultMatchLimit))
	}
	root := project(t, map[string]string{
		"a.go": source.String(),
		"b.go": "package p\nfunc B() {\n// hit\n}\n",
	})
	out, stderr, code := run(t, root, "--grep", "hit", "--limit", "101")
	if code != 0 || !strings.Contains(stderr, "matching lines cut at 1000 lines; 1 definitions") ||
		strings.Count(out, "\t// hit\n") != defaultBodyLimit || !strings.HasSuffix(out, "b.go:2-4  func B()\n") {
		t.Fatalf("code=%d, matching lines=%d, output ends with %q, stderr=%q",
			code, strings.Count(out, "\t// hit\n"), out[max(0, len(out)-60):], stderr)
	}
}

func TestAmbiguityPastLimit(t *testing.T) {
	root := project(t, map[string]string{
		"a.py": "class A:\n    def run(self): pass\n    def reset(self): pass\n",
		"b.py": "class B:\n    def run(self): pass\n    def reset(self): pass\n",
		"c.py": "class C:\n    def run(self): pass\n",
	})
	out, stderr, code := run(t, root, "--name", "^run$", "--limit", "1")
	if code != 0 || strings.Count(out, "\n") != 1 || !strings.Contains(stderr, "showing 1 of 3 definitions") ||
		!strings.Contains(stderr, "run is defined in 3 containers: A, B, C") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out, stderr)
	}
	out, stderr, code = run(t, root, "--name", "^(run|reset)$", "--limit", "1")
	if code != 0 || strings.Count(out, "\n") != 1 || !strings.Contains(stderr, "showing 1 of 5 definitions") ||
		strings.Contains(stderr, "is defined in") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out, stderr)
	}
}

func TestScanDeterminism(t *testing.T) {
	root := project(t, map[string]string{
		"a.go":   "package p\nfunc A() { /* hit */ }\n",
		"a/x.go": "package p\nfunc X() { /* hit */ }\n",
		"b.go":   "package p\nfunc B() { /* hit */ }\nfunc C() { /* hit */ }\n",
		"z.go":   "package p\nfunc Z() { /* hit */ }\n",
	})
	original := runtime.GOMAXPROCS(0)
	t.Cleanup(func() { runtime.GOMAXPROCS(original) })
	for _, mode := range [][]string{{"--body"}, {"--grep", "hit"}, {"--json", "--body"}, {"--json", "--grep", "hit"}} {
		t.Run(strings.Join(mode, " "), func(t *testing.T) {
			args := append([]string{"b.go:3", ".", "--limit", "2"}, mode...)
			runtime.GOMAXPROCS(1)
			wantOut, wantErr, wantCode := run(t, root, args...)
			runtime.GOMAXPROCS(original)
			out, stderr, code := run(t, root, args...)
			if out != wantOut || stderr != wantErr || code != wantCode {
				t.Fatalf("code=%d stdout=%q stderr=%q, want code=%d stdout=%q stderr=%q", code, out, stderr, wantCode, wantOut, wantErr)
			}
		})
	}
}

func TestScanWriteErrorSuppressesNotices(t *testing.T) {
	root := project(t, map[string]string{
		"a.go": "package p\nfunc A() {}\nfunc B() {}\n",
	})
	out, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	code := Run([]string{"--limit", "1"}, root, out, &stderr)
	if code != 2 || !strings.HasPrefix(stderr.String(), "zazat: write: ") || strings.Count(stderr.String(), "\n") != 1 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestScanRootOrder(t *testing.T) {
	const source = "package p\nfunc A() {}\n"
	t.Run("overlapping", func(t *testing.T) {
		cwd := project(t, map[string]string{".hid/a.go": source, "z.go": source})
		expectScanPaths(t, cwd, []string{".", ".hid"}, "z.go", ".hid/a.go")
	})
	t.Run("ancestor", func(t *testing.T) {
		root := project(t, map[string]string{"proj/a.go": source, "zz/b.go": source})
		outside := filepath.ToSlash(filepath.Join(root, "zz", "b.go"))
		expectScanPaths(t, filepath.Join(root, "proj"), []string{".."}, "a.go", outside)
	})
	t.Run("mixed", func(t *testing.T) {
		root := project(t, map[string]string{"proj/-x/f.go": source, "a.go": source})
		outside := filepath.ToSlash(filepath.Join(root, "a.go"))
		expectScanPaths(t, filepath.Join(root, "proj"), []string{"./-x", outside}, outside, "-x/f.go")
	})
}

func expectScanPaths(t *testing.T, cwd string, args []string, paths ...string) {
	t.Helper()
	out, stderr, code := run(t, cwd, append([]string{"--no-signature"}, args...)...)
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	var want []string
	for _, path := range paths {
		want = append(want, path+":2  function  A")
	}
	expectLines(t, out, want...)
}

func TestScanLineRootOrder(t *testing.T) {
	const source = "package p\nfunc A() {}\nfunc B() {}\n"
	root := project(t, map[string]string{"a/x.go": source, "z.go": source})
	out, stderr, code := run(t, root, "--no-signature", "z.go:3", "a/x.go:3", "a")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "a/x.go:2  function  A", "a/x.go:3  function  B", "z.go:3  function  B")
}

func TestMarkdownLanguageAndOutput(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package a\nfunc F() {}\n", "b.md": "# Parent\n## Child\n", "c.markdown": "# Other\n"})
	out, stderr, code := run(t, root, "--lang", "md")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "b.md:1-2  # Parent", "b.md:2  ## Child", "c.markdown:1  # Other")
	out, stderr, code = run(t, root, "--in", "Parent", "--lang", "markdown")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "b.md:2  ## Child")
	out, stderr, code = run(t, root, "--lang", "go,md", "-k", "heading")
	if code != 0 || stderr != "" || strings.Contains(out, "a.go") {
		t.Fatalf("out=%q code=%d stderr=%q", out, code, stderr)
	}
	expectLines(t, out, "b.md:1-2  # Parent", "b.md:2  ## Child", "c.markdown:1  # Other")
}

func TestMarkdownContainerOutput(t *testing.T) {
	root := project(t, map[string]string{"one.md": "# Title\n## Section\n### Child\n", "two.md": "# First\n## Section\n# Second\n## Other\n"})
	out, stderr, code := run(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	expectLines(t, out, "one.md:1-3  # Title", "one.md:2-3  ## Section", "one.md:3  ### Child", "two.md:1-2  # First", "two.md:2  ## Section", "two.md:3-4  # Second", "two.md:4  ## Other")
	out, stderr, code = run(t, root, "--json")
	if code != 0 || stderr != "" || !strings.Contains(out, `"container":"Title","qualified_name":"Title.Section"`) || !strings.Contains(out, `"container":"First","qualified_name":"First.Section"`) {
		t.Fatalf("out=%q code=%d stderr=%q", out, code, stderr)
	}
}

func TestMarkdownBlankLineSelection(t *testing.T) {
	root := project(t, map[string]string{"a.md": "# Parent\n## First\ntext\n\n## Second\n\n"})
	for _, tc := range []struct{ path, want string }{
		{"a.md:4", "2-4  ## First"},
		{"a.md:6", "5-6  ## Second"},
	} {
		out, stderr, code := run(t, root, tc.path)
		if code != 0 || stderr != "" || !strings.Contains(out, tc.want) {
			t.Errorf("%s: code=%d out=%q stderr=%q", tc.path, code, out, stderr)
		}
	}
}

func TestMarkdownDottedContainer(t *testing.T) {
	root := project(t, map[string]string{"a.md": "# v1.2 Notes\n## Child\n## Other\n", "b.md": "# 2 Notes\n## Child\n"})
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"--in", "v1.2 Notes"}, []string{"a.md:2  ## Child", "a.md:3  ## Other"}},
		{[]string{"--in", "v1.2 Notes", "--name", "^Child$"}, []string{"a.md:2  ## Child"}},
	} {
		out, stderr, code := run(t, root, tc.args...)
		if code != 0 || stderr != "" {
			t.Fatalf("%v: code=%d stderr=%q", tc.args, code, stderr)
		}
		expectLines(t, out, tc.want...)
	}
}

func TestEmptyPathIsUsageError(t *testing.T) {
	root := project(t, map[string]string{"a.go": userSrc})
	for _, args := range [][]string{{""}, {"a.go", ""}} {
		stdout, stderr, code := run(t, root, args...)
		if code != 2 || stdout != "" || stderr != "zazat: PATH must not be empty\n" {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}
