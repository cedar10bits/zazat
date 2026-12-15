package walk

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

func goOnly(p string) bool { return strings.HasSuffix(p, ".go") }

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, root, files)
	return root
}

func collect(t *testing.T, cwd string, args ...string) []string {
	t.Helper()
	plan, errs := Prepare(cwd, args, goOnly)
	if len(errs) > 0 {
		t.Fatalf("Prepare: %v", errs)
	}
	var got []string
	if werrs := plan.Walk(goOnly, Filter{maxDepth: -1}, func(p string, _ []definition.LineRange) {
		rel, err := filepath.Rel(cwd, p)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.ToSlash(rel))
	}); len(werrs) > 0 {
		t.Fatalf("Walk: %v", werrs)
	}
	return got
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestGitignorePatterns(t *testing.T) {
	root := repo(t, map[string]string{
		".gitignore": strings.Join([]string{
			"# comment", "", "*.gen.go", "/top.go", "build/", "!keep.gen.go",
			"docs/**/skip.go", "a/**/b.go", "\\#hash.go", "trail.go  ", "[!x]bang.go", "foo**",
			"Dir*", "!Dir/inner.go",
		}, "\r\n") + "\r\n",
		"main.go":               "",
		"top.go":                "",
		"sub/top.go":            "",
		"x.gen.go":              "",
		"keep.gen.go":           "",
		"build/out.go":          "",
		"sub/build":             "",
		"sub/build.go":          "",
		"docs/skip.go":          "",
		"docs/a/b/skip.go":      "",
		"docs/a/keep.go":        "",
		"a/b.go":                "",
		"a/x/y/b.go":            "",
		"a/x/c.go":              "",
		"#hash.go":              "",
		"trail.go":              "",
		"abang.go":              "",
		"xbang.go":              "",
		"foobar.go":             "",
		"Dir/inner.go":          "",
		"notes.txt":             "",
		"sub/.gitignore":        "!x.gen.go\nlocal.go\n",
		"sub/x.gen.go":          "",
		"sub/local.go":          "",
		"sub/deeper/local.go":   "",
		"other/local.go":        "",
		"sub/deeper/.gitignore": "",
	})
	expect(t, collect(t, root, "."),
		"main.go", "a/x/c.go", "sub/top.go", "keep.gen.go", "sub/build.go", "docs/a/keep.go",
		"xbang.go", "sub/x.gen.go", "other/local.go")
}

func TestRunFromSubdirectoryAppliesAncestorIgnore(t *testing.T) {
	root := repo(t, map[string]string{
		".gitignore":        "ignored.go\n/sub/rooted.go\n",
		"sub/.gitignore":    "mid.go\n",
		"sub/in/.gitignore": "deep.go\n",
		"sub/in/ignored.go": "",
		"sub/in/mid.go":     "",
		"sub/in/deep.go":    "",
		"sub/in/ok.go":      "",
		"sub/rooted.go":     "",
		"sub/in/rooted.go":  "",
	})
	cwd := filepath.Join(root, "sub", "in")
	expect(t, collect(t, cwd, "."), "ok.go", "rooted.go")
}

func TestOutsideCwdAndOutsideRepo(t *testing.T) {
	base := t.TempDir()
	write(t, base, map[string]string{
		"proj/.gitignore":  "*.skip.go\n",
		"proj/a.go":        "",
		"proj/b.skip.go":   "",
		"other/.gitignore": "x.go\n",
		"other/x.go":       "",
		"other/y.go":       "",
		".gitignore":       "y.go\n",
	})
	cwd := filepath.Join(base, "proj")
	expect(t, collect(t, cwd, "../other"), "../other/y.go")
	expect(t, collect(t, cwd), "a.go")
}

func TestIgnoredDirectoryIsNotRevivedByNegation(t *testing.T) {
	root := repo(t, map[string]string{
		".gitignore":     "vendor/\n!vendor/keep.go\n",
		"vendor/keep.go": "",
		"vendor/drop.go": "",
		"main.go":        "",
	})
	expect(t, collect(t, root, "."), "main.go")
}

func TestHiddenAndExplicit(t *testing.T) {
	root := repo(t, map[string]string{
		".gitignore":      "ignored.go\nignoreddir/\n",
		".hidden/a.go":    "",
		".hid.go":         "",
		"ignored.go":      "",
		"ignoreddir/b.go": "",
		"visible.go":      "",
		"readme.md":       "",
	})
	expect(t, collect(t, root, "."), "visible.go")
	expect(t, collect(t, root, ".hid.go", "ignored.go", ".hidden", "ignoreddir"),
		".hid.go", "ignored.go", ".hidden/a.go", "ignoreddir/b.go")
}

func TestIgnoredDirectoryAsPathUsesOnlyItsOwnIgnores(t *testing.T) {
	root := repo(t, map[string]string{
		".gitignore":               "ignoreddir/\n*.skip.go\n",
		"ignoreddir/.gitignore":    "local.go\n",
		"ignoreddir/a.go":          "",
		"ignoreddir/b.skip.go":     "",
		"ignoreddir/local.go":      "",
		"ignoreddir/sub/c.go":      "",
		"ignoreddir/sub/d.skip.go": "",
	})
	expect(t, collect(t, root, "ignoreddir"),
		"ignoreddir/a.go", "ignoreddir/b.skip.go", "ignoreddir/sub/c.go", "ignoreddir/sub/d.skip.go")
}

func TestSymlinks(t *testing.T) {
	root := repo(t, map[string]string{
		"real/a.go": "",
		"top.go":    "",
	})
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "linkdir")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(filepath.Join(root, "top.go"), filepath.Join(root, "link.go")); err != nil {
		t.Skip(err)
	}
	expect(t, collect(t, root, "."), "real/a.go", "top.go")
	expect(t, collect(t, root, "linkdir"), "linkdir/a.go")
	expect(t, collect(t, root, "link.go"), "link.go")
}

func TestDuplicateArguments(t *testing.T) {
	root := repo(t, map[string]string{"sub/a.go": "", "b.go": ""})
	expect(t, collect(t, root, ".", "sub", "./sub/a.go", "sub/../b.go", "sub"), "b.go", "sub/a.go")
}

func TestArgumentErrors(t *testing.T) {
	root := repo(t, map[string]string{"a.go": "", "notes.txt": ""})
	_, errs := Prepare(root, []string{"a.go", "sub/../missing", "notes.txt", filepath.Join(root, "gone.go")}, goOnly)
	if len(errs) != 3 {
		t.Fatalf("errs = %v", errs)
	}
	if !errs[0].Missing || errs[0].Arg != filepath.Join(root, "missing") || !errors.Is(errs[0].Err, os.ErrNotExist) {
		t.Errorf("errs[0] = %+v", errs[0])
	}
	if errs[1].Missing || errs[1].Arg != filepath.Join(root, "notes.txt") || errs[1].Err.Error() != "unsupported file type" {
		t.Errorf("errs[1] = %+v", errs[1])
	}
	if !errs[2].Missing || errs[2].Arg != filepath.Join(root, "gone.go") {
		t.Errorf("errs[2] = %+v", errs[2])
	}
}

func TestUnreadableDirectoryIsReportedAndSkipped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod cannot deny read access on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	root := repo(t, map[string]string{"ok.go": "", "locked/x.go": ""})
	locked := filepath.Join(root, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	plan, errs := Prepare(root, []string{"."}, goOnly)
	if errs != nil {
		t.Fatal(errs)
	}
	var got []string
	werrs := plan.Walk(goOnly, Filter{maxDepth: -1}, func(p string, _ []definition.LineRange) { got = append(got, filepath.Base(p)) })
	if len(werrs) != 1 || !errors.Is(werrs[0], os.ErrPermission) {
		t.Errorf("werrs = %v", werrs)
	}
	if len(got) != 1 || got[0] != "ok.go" {
		t.Errorf("got = %v", got)
	}
}

func TestFiltersAndLineArguments(t *testing.T) {
	root := repo(t, map[string]string{"a.go": "package p", "a_test.go": "package p", "sub/b.go": "package p"})
	filter, err := NewFilter(1, []string{"!.*", "!*_test.go"}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	plan, errs := Prepare(root, []string{".", "a.go:2:4"}, goOnly)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	var got []string
	plan.Walk(goOnly, filter, func(p string, lines []definition.LineRange) {
		if lines != nil {
			t.Errorf("%s: got lines %v, want whole file", p, lines)
		}
		got = append(got, filepath.Base(p))
	})
	expect(t, got, "a.go")
	for _, glob := range []string{"!", "[", "{a,b}"} {
		if _, err := NewFilter(-1, []string{glob}, false, false); err == nil {
			t.Errorf("accepted %q", glob)
		}
	}
}

func TestLiteralColonFileInWalk(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reserves colons in file names for alternate data streams")
	}
	root := repo(t, map[string]string{"colon:part.go": "package p"})
	plan, errs := Prepare(root, []string{".", "colon:part.go:2:4"}, goOnly)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	var got []string
	werrs := plan.Walk(goOnly, Filter{maxDepth: -1}, func(p string, lines []definition.LineRange) {
		if lines != nil {
			t.Errorf("%s: got lines %v, want whole file", p, lines)
		}
		got = append(got, filepath.Base(p))
	})
	if len(werrs) != 0 {
		t.Fatal(werrs)
	}
	expect(t, got, "colon:part.go")
}

func TestWindowsLineArgumentWithAlternateDataStream(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("this test requires Windows alternate data streams")
	}
	root := repo(t, map[string]string{"a.go": "package p"})
	file := filepath.Join(root, "a.go")
	stream := file + ":7"
	if err := os.WriteFile(stream, []byte("alternate stream"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, errs := Prepare(root, []string{stream}, goOnly)
	if len(errs) != 0 {
		t.Fatal(errs[0].Err)
	}
	if len(plan.roots) != 1 || plan.roots[0].abs != file {
		t.Fatalf("got roots %v, want %s", plan.roots, file)
	}
	if got, want := plan.roots[0].lines, (definition.LineRange{Start: 7, End: 7}); len(got) != 1 || got[0] != want {
		t.Errorf("got lines %v, want %v", got, want)
	}
}

func TestPlanExplicit(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"named.go": "", "line.go": "", "walked.go": ""})
	plan, errs := Prepare(root, []string{".", "./named.go", "line.go:1"}, goOnly)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	for path, want := range map[string]bool{".": false, "named.go": true, "line.go": true, "walked.go": false} {
		if got := plan.Explicit(filepath.Join(root, path)); got != want {
			t.Errorf("Explicit(%q) = %t, want %t", path, got, want)
		}
	}
}

func TestRawAbsolute(t *testing.T) {
	cwd := t.TempDir()
	sep := string(filepath.Separator)
	if got, want := rawAbsolute(cwd, "a/../b.go"), cwd+sep+"a/../b.go"; got != want {
		t.Errorf("relative = %q, want %q", got, want)
	}
	if got, want := rawAbsolute(cwd, ""), cwd+sep; got != want {
		t.Errorf("empty = %q, want %q", got, want)
	}
	if got := rawAbsolute(cwd, filepath.Join(cwd, "x")); got != filepath.Join(cwd, "x") {
		t.Errorf("absolute = %q", got)
	}
}

func TestWindowsRootAndDriveRelativePaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("root-relative and drive-relative paths exist only on Windows")
	}
	root := repo(t, map[string]string{"src/a.go": "package p"})
	vol := filepath.VolumeName(root)
	want := filepath.Join(root, "src", "a.go")
	for name, arg := range map[string]string{
		"root-relative":  strings.TrimPrefix(want, vol),
		"drive-relative": vol + filepath.Join("src", "a.go"),
	} {
		t.Run(name, func(t *testing.T) {
			plan, errs := Prepare(root, []string{arg}, goOnly)
			if errs != nil {
				t.Fatal(errs[0].Err)
			}
			if !plan.Explicit(want) {
				t.Errorf("%q did not resolve to %q", arg, want)
			}
		})
	}
}
