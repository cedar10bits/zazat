package walk

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

func collectHidden(t *testing.T, root string, args ...string) []string {
	t.Helper()
	p, errs := Prepare(root, args, goOnly)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	f, err := NewFilter(-1, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if errs := p.Walk(goOnly, f, func(path string, _ []definition.LineRange) {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.ToSlash(rel))
	}); len(errs) > 0 {
		t.Fatal(errs)
	}
	sort.Strings(got)
	return got
}

func TestHiddenSkipGitAndSymlinks(t *testing.T) {
	root := repo(t, map[string]string{".git/a.go": "", ".gitignore": ".ignored.go\n", ".ignored.go": "", ".visible.go": "", "real.go": "", "nested/.git": "gitdir: nowhere\n", "nested/a.go": ""})
	if err := os.Symlink(filepath.Join(root, "real.go"), filepath.Join(root, ".link.go")); err != nil {
		t.Fatal(err)
	}
	expect(t, collectHidden(t, root), ".visible.go", "real.go", "nested/a.go")
}

func TestExcludePatternsAndStart(t *testing.T) {
	root := repo(t, map[string]string{
		".git/info/exclude": "# comment\r\n/root.go\r\ndrop/\r\nignored/\r\n*.tmp.go\r\nkeep.go\r\n[!x]bang.go\r\n",
		".gitignore":        "!keep.go\n", "root.go": "", "sub/root.go": "", "keep.go": "", "drop/file.go": "", "ignored/a.tmp.go": "", "ignored/ok.go": "", "sub/keep.go": "", "sub/.gitignore": "!keep.go\n", "abang.go": "", "xbang.go": "", "ok.go": "",
	})
	expect(t, collect(t, root), "keep.go", "ok.go", "sub/keep.go", "sub/root.go", "xbang.go")
	expect(t, collect(t, root, "sub"), "sub/keep.go", "sub/root.go")
	expect(t, collect(t, root, "ignored"), "ignored/a.tmp.go", "ignored/ok.go")
}

func TestGitFileAndCommonDirExclude(t *testing.T) {
	for _, worktree := range []bool{false, true} {
		t.Run(map[bool]string{false: "submodule", true: "worktree"}[worktree], func(t *testing.T) {
			base := t.TempDir()
			files := map[string]string{"repo/.git": "gitdir: ../metadata/work\n", "repo/skip.go": "", "repo/ok.go": ""}
			if worktree {
				files["metadata/work/commondir"] = "../common\n"
				files["metadata/common/info/exclude"] = "skip.go\n"
			} else {
				files["metadata/work/info/exclude"] = "skip.go\n"
			}
			write(t, base, files)
			root := filepath.Join(base, "repo")
			expect(t, collectHidden(t, root), "ok.go")
		})
	}
}

func TestNestedRepoExcludeScope(t *testing.T) {
	root := repo(t, map[string]string{".git/info/exclude": "outer.go\n", "outer.go": "", "child/.git/info/exclude": "/inner.go\n", "child/inner.go": "", "child/outer.go": "", "child/ok.go": "", "sibling/inner.go": ""})
	expect(t, collect(t, root), "child/ok.go", "sibling/inner.go")
	expect(t, collect(t, root, "child"), "child/ok.go", "child/outer.go")
}

func TestOutsideRepoDoesNotReadExclude(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{".gitignore": "local.go\n", "local.go": "", "visible.go": "", "sub/.gitignore": "skip.go\n", "sub/skip.go": "", "sub/ok.go": ""})
	expect(t, collect(t, root), "sub/ok.go", "visible.go")
}

func TestIgnoreFileLongLineKeepsLaterPatterns(t *testing.T) {
	long := "#" + strings.Repeat("x", 70*1024)
	root := repo(t, map[string]string{".gitignore": long + "\nskip.go\n", "skip.go": "", "ok.go": ""})
	expect(t, collect(t, root), "ok.go")
}
