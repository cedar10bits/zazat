package cli

import (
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
		{[]string{"--sig", "alpha", "-i", "--no-signature"}, "Alpha", "Beta", 0},
		{[]string{"--sig", "["}, "invalid regexp", "", 2},
	} {
		out, err, code := run(t, root, tc.args...)
		if code != tc.code || !strings.Contains(out+err, tc.want) || (tc.absent != "" && strings.Contains(out+err, tc.absent)) {
			t.Errorf("%v: %d %q %q", tc.args, code, out, err)
		}
	}
	out, _, _ := run(t, root, "--help")
	for _, want := range []string{"--sig"} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q", want)
		}
	}
}
