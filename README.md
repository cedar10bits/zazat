# zazat

A CLI that lists and searches definitions (functions, methods, types, fields, constants, variables) in source code and headings in Markdown across directories. Supported languages: Go, Python, TypeScript, JavaScript, Markdown.

Download the archive for your OS and CPU from [GitHub Releases](https://github.com/cedar10bits/zazat/releases), extract it, and put `zazat` somewhere on your PATH.

To build from source, clone the repository and run the following (Go 1.27 or later is required).

```sh
go install .
```

By default the output is one definition per line: `path:start-end  [container] signature`. When PATH is a single file the path is omitted, and a one-line definition prints only `start`. Directories are walked recursively, honoring `.gitignore` and `.git/info/exclude`. Hidden files are included with `--hidden`. JavaScript and TypeScript files whose average line length is 1000 bytes or more are skipped; `--include-minified` includes them.

## Find by name

```sh
zazat internal --name '^Extract' -k function,method
```

- The regular expression is an unanchored match; add anchors yourself.
- Without `-k`, fields are not shown. Use `-k field` to show them.
- Local definitions inside function bodies are not printed, because they cannot be referenced by name from outside. A JS file wrapped entirely in an IIFE prints nothing.
- A Python `self.x` assigned inside a method can be shown as a class field with `-k field`.
- Output stops at 200 definitions; a notice on stderr gives the number omitted. Lift the limit with `--limit N` or `--no-limit`.
- Bodies are not printed. Add `--body`.

## Read definitions from matching lines

```sh
zazat internal --grep 'Collapse'
```

Matching lines are printed with line numbers under the innermost definition that contains them. Matching is purely textual and includes comments.

- Matching lines outside any definition are not printed.
- At most 10 lines per definition and 50 definitions; lift both with `--no-limit`.
- A field is the owner of a matching line only with `-k field` or `--in`; otherwise the line belongs to its type.
- Read a definition's body with `PATH:LINE[-END]`. The line numbers in `--grep` output can be used.

```sh
zazat internal/python/pyparse/parse.go --name '^Parse$' --body
```

- `--body` prints at most 1000 lines; lift the limit with `--no-limit`.
- A Python docstring is shown as its summary line only; `--doc` prints it in full.

## List all members of a type

```sh
zazat internal/python/pyparse --in File
```

- `--in` matches the container exactly. Nested types are `Outer.Inner`.
- Without `-k`, all kinds including fields are shown. For methods only, use `-k method`.
- Members reached through inheritance or traits are not included.
- Exit status is 1 when no match is found.

## License

MIT. Release archives include `THIRD_PARTY_LICENSES`, which collects the licenses of the dependencies and of Go itself.
