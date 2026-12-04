package cli

import (
	"encoding/json"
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
	for _, want := range []string{"'!...' excludes", "1: direct children only", "--sig", "--json", "--no-limit with jq"} {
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
	out, _, _ = run(t, root, "--json", "--numbered-body", "--doc", "--no-signature", "--long")
	if strings.Contains(out, `"signature"`) || strings.Contains(out, `"declared_type"`) || strings.Contains(out, "docstring lines") || strings.Contains(out, `1\t`) || !strings.Contains(out, "# C docs") {
		t.Error(out)
	}
	out, _, _ = run(t, root, "--json")
	if strings.Contains(out, `"body"`) || strings.Contains(out, `"declared_type"`) {
		t.Error(out)
	}
}

func TestJSONBodyLimitSkipsLargeAndKeepsSmall(t *testing.T) {
	root := project(t, map[string]string{"a.py": "def a():\n" + strings.Repeat("    pass\n", 999) + "def b():\n    pass\ndef c(): pass\n"})
	out, err, code := run(t, root, "--json", "--body")
	if code != 0 || !strings.Contains(err, "2 definitions shown without full body") {
		t.Fatalf("%d %s", code, err)
	}
	rows := strings.Split(strings.TrimSpace(out), "\n")
	if len(rows) != 3 || !strings.Contains(rows[0], `"body"`) || strings.Contains(rows[1], `"body"`) || strings.Contains(rows[2], `"body"`) {
		t.Fatal(out)
	}
	root = project(t, map[string]string{"a.py": "def a():\n" + strings.Repeat("    pass\n", 999) + "    pass\ndef b(): pass\n"})
	out, err, code = run(t, root, "--json", "--body")
	rows = strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || !strings.Contains(err, "1 definitions") || strings.Contains(rows[0], `"body"`) || !strings.Contains(rows[1], `"body"`) {
		t.Fatalf("%d %s %s", code, err, out)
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

func TestBodyCRRemoval(t *testing.T) {
	root := project(t, map[string]string{"a.go": "package p\r\nfunc A() {\r\n println(1)\r\n}\r\n"})
	for _, args := range [][]string{{"--body"}, {"--numbered-body"}, {"--json", "--body"}} {
		out, err, code := run(t, root, args...)
		if code != 0 || err != "" || strings.Contains(out, "\r") || strings.Contains(out, `\r`) || !strings.Contains(out, "println(1)") {
			t.Errorf("%v: %d %q %q", args, code, out, err)
		}
	}
}
