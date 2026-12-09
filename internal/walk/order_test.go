package walk

import (
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cedar10bits/zazat/internal/definition"
)

func TestRootKey(t *testing.T) {
	for _, tc := range []struct {
		path string
		dir  bool
		want string
	}{
		{"/", true, "/"},
		{"C:/", true, "C:/"},
		{"c:/", true, "C:/"},
		{"c:/Lower", true, "C:/Lower/"},
		{"/a", true, "/a/"},
		{"/a.go", false, "/a.go"},
	} {
		r := root{abs: filepath.FromSlash(tc.path), isDir: tc.dir}
		if got := rootKey(r); got != tc.want {
			t.Errorf("rootKey(%+v) = %q, want %q", r, got, tc.want)
		}
	}
}

func TestRootSort(t *testing.T) {
	roots := []root{
		{abs: "C:/z"},
		{abs: "D:/a"},
		{abs: "c:/a"},
		{abs: "C:/m"},
		{abs: filepath.FromSlash("/a0.go")},
		{abs: filepath.FromSlash("/a"), isDir: true},
		{abs: filepath.FromSlash("/a.go")},
		{abs: filepath.FromSlash("/a-b.go")},
		{abs: filepath.FromSlash("/-x.go")},
		{abs: filepath.FromSlash("/"), isDir: true},
	}
	slices.SortFunc(roots, compareRoots)
	var got []string
	for _, r := range roots {
		got = append(got, rootKey(r))
	}
	want := []string{"/", "/-x.go", "/a-b.go", "/a.go", "/a/", "/a0.go", "C:/a", "C:/m", "C:/z", "D:/a"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

type emission struct {
	path  string
	lines []definition.LineRange
}

type walkArgument struct {
	abs   string
	isDir bool
	line  int
}

func TestWalkOrderProperty(t *testing.T) {
	const seed1, seed2 = 0x5a617a6174, 0x0d3e
	rng := rand.New(rand.NewPCG(seed1, seed2))
	alphabet := []rune("-.! 0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_~é界")
	for iteration := range 200 {
		t.Run(strconv.Itoa(iteration), func(t *testing.T) {
			t.Logf("PCG seed (%#x, %#x)", seed1, seed2)
			base := t.TempDir()
			tree := filepath.Join(base, "tree")
			sub := filepath.Join(tree, "a")
			dirs := []string{tree, sub, filepath.Join(tree, ".hid")}
			files := map[string]string{
				"a.go": "", "a-b.go": "", "a0.go": "", "a space/x.go": "",
				"a/x.go": "", ".hid/x.go": "", ".git/skip.go": "",
			}
			var candidates []walkArgument
			for i := range 24 {
				name := string(alphabet[rng.IntN(len(alphabet))]) + strconv.Itoa(i) + string(alphabet[rng.IntN(len(alphabet))]) + "x"
				parent := dirs[rng.IntN(len(dirs))]
				if rng.IntN(2) == 0 {
					name += ".go"
				}
				path := filepath.Join(parent, name)
				if rng.IntN(3) == 0 {
					dirs = append(dirs, path)
				} else {
					rel, err := filepath.Rel(tree, path)
					if err != nil {
						t.Fatal(err)
					}
					files[rel] = ""
				}
			}
			write(t, tree, files)
			for _, dir := range dirs {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				candidates = append(candidates, walkArgument{abs: dir, isDir: true})
			}
			names := slices.Sorted(maps.Keys(files))
			for _, name := range names {
				if goOnly(name) {
					candidates = append(candidates, walkArgument{abs: filepath.Join(tree, name)})
				}
			}
			cwd := []string{tree, sub, base}[iteration%3]
			hidden := iteration%2 == 0
			check := func(args []string, roots []walkArgument) []emission {
				t.Helper()
				plan, errs := Prepare(cwd, args, goOnly)
				if len(errs) != 0 {
					t.Fatalf("Prepare(%q): %v", args, errs)
				}
				var got []emission
				if errs := plan.Walk(goOnly, Filter{maxDepth: -1, hidden: hidden}, func(path string, lines []definition.LineRange) {
					got = append(got, emission{filepath.ToSlash(path), lines})
				}); len(errs) != 0 {
					t.Fatalf("Walk(%q): %v", args, errs)
				}
				if want := expectedWalk(t, roots, hidden); !reflect.DeepEqual(got, want) {
					t.Fatalf("Walk(%q), hidden=%t\ngot  %v\nwant %v", args, hidden, got, want)
				}
				return got
			}
			single := check([]string{tree}, []walkArgument{{abs: tree, isDir: true}})
			prefix := filepath.ToSlash(tree) + "/"
			for i := 1; i < len(single); i++ {
				if strings.TrimPrefix(single[i-1].path, prefix) >= strings.TrimPrefix(single[i].path, prefix) {
					t.Fatalf("single-root output is out of order at %q and %q", single[i-1].path, single[i].path)
				}
			}
			var args []string
			var roots []walkArgument
			for i := range 3 + rng.IntN(12) {
				arg := candidates[rng.IntN(len(candidates))]
				if i == 0 {
					arg = walkArgument{abs: cwd, isDir: true}
				} else if i == 1 && cwd == sub {
					arg = walkArgument{abs: tree, isDir: true}
				} else if !arg.isDir && rng.IntN(2) == 0 {
					arg.line = 1 + rng.IntN(5)
				}
				path := arg.abs
				if i < 2 || rng.IntN(2) == 0 {
					var err error
					path, err = filepath.Rel(cwd, path)
					if err != nil {
						t.Fatal(err)
					}
				}
				if arg.line != 0 {
					path += ":" + strconv.Itoa(arg.line)
				}
				args = append(args, path)
				roots = append(roots, arg)
				if rng.IntN(4) == 0 {
					args = append(args, path)
					roots = append(roots, arg)
				}
			}
			rng.Shuffle(len(args), func(i, j int) {
				args[i], args[j] = args[j], args[i]
				roots[i], roots[j] = roots[j], roots[i]
			})
			check(args, roots)
		})
	}
}

func expectedWalk(t *testing.T, roots []walkArgument, hidden bool) []emission {
	t.Helper()
	type selection struct {
		path  string
		lines []definition.LineRange
		whole bool
		dir   bool
	}
	byKey := make(map[string]selection)
	for _, r := range roots {
		key := filepath.ToSlash(r.abs)
		if r.isDir {
			key = strings.TrimSuffix(key, "/") + "/"
		}
		entry := byKey[key]
		entry.path, entry.dir = r.abs, r.isDir
		if r.line == 0 {
			entry.whole = true
			entry.lines = nil
		} else if !entry.whole {
			entry.lines = append(entry.lines, definition.LineRange{Start: r.line, End: r.line})
		}
		byKey[key] = entry
	}
	seen := make(map[string]bool)
	var want []emission
	add := func(path string, lines []definition.LineRange) {
		path = filepath.ToSlash(path)
		if !seen[path] {
			seen[path] = true
			want = append(want, emission{path, lines})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(byKey)) {
		entry := byKey[key]
		if !entry.dir {
			add(entry.path, entry.lines)
			continue
		}
		var relative []string
		err := filepath.WalkDir(entry.path, func(path string, d fs.DirEntry, err error) error {
			if err != nil || path == entry.path {
				return err
			}
			if d.Name() == ".git" || (!hidden && strings.HasPrefix(d.Name(), ".")) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.IsDir() && d.Type()&fs.ModeSymlink == 0 && goOnly(path) {
				rel, err := filepath.Rel(entry.path, path)
				if err != nil {
					return err
				}
				relative = append(relative, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("oracle walking %s: %v", entry.path, err)
		}
		slices.Sort(relative)
		for _, rel := range relative {
			add(filepath.Join(entry.path, filepath.FromSlash(rel)), nil)
		}
	}
	return want
}
