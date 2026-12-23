# zazat

zazat lists and searches source code definitions (functions, methods, types, fields,
constants, variables) and Markdown headings across directories. Coding agents and
people can find a definition and read only the range they need, reducing tool calls
and the amount of text read.

Supported languages: Go, Python, TypeScript and Markdown. JavaScript is also supported
through the TypeScript parser, including common CommonJS patterns; definitions inside
an IIFE or UMD wrapper are not printed.

Inspired by [zat](https://github.com/bglgwyng/zat), a code outline viewer for LLM
coding agents. zazat is a separate Go program with its own parsers.

```sh
zazat main.go
```

```text
10-17  func main()
```

```sh
zazat main.go --grep Getwd
```

```text
10-17  func main()
11		cwd, err := os.Getwd()
```

## Install

On macOS or Linux, install with [Homebrew](https://brew.sh).

```sh
brew install cedar10bits/tap/zazat
```

Alternatively, download the archive for your OS and CPU from
[GitHub Releases](https://github.com/cedar10bits/zazat/releases), extract it,
and put `zazat` somewhere on your PATH.

The macOS binary is not signed or notarized, so Gatekeeper may block it when the archive was downloaded with a browser.
Run `xattr -d com.apple.quarantine zazat` on the extracted binary to clear that.

To build from source with Go 1.27 or later, clone the repository and run the following.

```sh
go install .
```

## Output and walking

By default the output is one definition per line: `path:start-end  [container] signature`.

- When PATH is a single file the path is omitted, and a one-line definition prints only `start`.
- Directories are walked recursively, honoring `.gitignore` and `.git/info/exclude`.
  `--no-ignore` disables those rules.
- Symlinks met during a walk are skipped; name a symlink as PATH to follow it.
- `-g GLOB` filters by a glob matched against paths relative to each PATH, not the
  printed path (`zazat internal -g 'cli/*.go'`); a `!` prefix excludes.
- Hidden entries are skipped during directory walks. `--hidden` includes them
  independently of `--no-ignore`.
- During directory walks, JavaScript and TypeScript files whose average line length
  is 1000 bytes or more are skipped. `--include-minified` includes them. A directly
  specified file is read.
- `--max-depth N` limits the walk depth; 1 lists direct children only.
- Local definitions inside function bodies are not printed, because they cannot be
  referenced by name from outside.
- JavaScript CommonJS export assignments, prototype members, and function or class
  assignments to named properties are shown as definitions.
- The text output-size limit is 16000 bytes. A notice on stderr gives the `--skip N`
  that continues it. `--limit N` caps the number of definitions. `--no-limit` removes
  the output-size limit and the per-definition cap on `--grep` matches.
  `--json` already removes both. You can combine `--limit` with `--json` but not
  with `--no-limit`.
- Bodies are not printed. Add `--body`.

## Filters

- `-k LIST` keeps the listed kinds: `function`, `method`, `type`, `field`, `constant`,
  `variable`, `heading`. Fields are shown only with `-k field` or
  [`--in`](#list-all-members-of-a-type).
- A Python `self.x` assigned inside a method can be shown as a class field with `-k field`.
- `--lang LIST` keeps the listed languages: `go`, `python` (`py`), `typescript` (`ts`),
  `javascript` (`js`), `markdown` (`md`).
- `--exported` keeps only exported definitions and `--unexported` only the rest.
  Combining them exits with status 2.
- For visibility, JS/TS `protected` counts as not exported, CommonJS export assignments
  mark referenced top-level definitions as exported, Markdown headings are always
  exported, and a recognized Python `__all__` decides module-level visibility.

## Find by name

```sh
zazat internal --name '^Extract' -k function,method
```

- `--name` matches the name, `-Q` the qualified name (`Type.method`), and `--sig`
  the signature.
- Each of `--name`, `--sig`, `--qualified`, `--in` and `--grep` may be specified once.
- The regular expression is an unanchored match; add anchors yourself.
- `-i` ignores case, `-F` treats the patterns as literal strings, and `-w` matches
  only at word boundaries. They apply to `--name`, `-Q`, `--sig` and `--grep`.

## Read definitions from matching lines

```sh
zazat internal --grep 'Malformed'
```

Matching lines are printed with line numbers under the innermost definition that
contains them. Matching is purely textual and includes comments.

- Matching lines outside any definition are not printed.
- Matching lines share the output-size limit, with an allowance of at least 10 matches
  per definition. `--no-limit` removes both limits; JSON output has neither.
- A line longer than 1000 bytes is cut around its first match when the cut, marker
  included, is shorter. `--max-columns N` changes the length and `--max-columns 0`
  keeps lines whole.
- A field is the owner of a matching line only with `-k field` or `--in`; otherwise
  the line belongs to its type.
- To read a matching definition's body, use the next section.

## Read a definition's body

Read a definition's body with `PATH:LINE[-END]`, optionally using a line number
from `--grep` output. The search above finds `Malformed` at line 43 of
`internal/python/pyparse/lex.go`. Use the following command to read the enclosing
definition.

```sh
zazat internal/python/pyparse/lex.go:43 --body
```

- In text output, `--body` shares the output-size limit. A definition larger than it ends with a
  `... lines N-M omitted (--no-limit)` line. A line longer than 1000 bytes is cut,
  keeping its head, when the cut, marker included, is shorter. `--max-columns 0`
  keeps lines whole.
- A Python docstring is shown as its summary line only. `--doc` prints it in full
  and starts each range at the leading doc comment.

## List all members of a type

```sh
zazat internal/python/pyparse --in File
```

- `--in` matches the container exactly. Nested types are `Outer.Inner`.
- Without `-k`, all kinds including fields are shown. For methods only, use `-k method`.
- Members reached through inheritance or traits are not included.

## Machine-readable output and exit codes

`--json` prints JSON Lines, one definition per object, with `kind`, `subkind`, `name`,
`container`, `qualified_name`, `signature`, `exported`, `language`, `path`,
`start_line`, `end_line` and `doc_start_line`, plus:

- `declared_type` for a field, constant or variable with a type annotation.
- `body` with `--body`, and `body_bytes_omitted`, the bytes removed from lines
  longer than `--max-columns`, when any were removed.
- `matches` with `--grep`, and `text_bytes_omitted` in a match counts the bytes
  removed from its text.

`--json` has no output-size limit or per-definition match cap; `--limit`, `--skip`
and `--max-columns` still apply. `--no-signature` omits both `signature` and
`declared_type`.

| Exit code | Meaning                                                                             |
| --------- | ----------------------------------------------------------------------------------- |
| 0         | Success                                                                             |
| 1         | No match                                                                            |
| 2         | Usage error (including an empty PATH), an unreadable path, or an invalid line range |

Exit code 1 comes with one of these messages on stderr.

- `zazat: no definitions found`
- `zazat: no definitions with matching lines` with `--grep`
- `zazat: --skip N skips all M definitions` when `--skip` skips every definition
- `zazat: --skip N skips the only definition` when `--skip` skips the sole definition

If a file or directory cannot be read during a walk, zazat prints the other results
and reports the error on stderr before exiting with code 2.

## Use from a coding agent

Paste this into an agent instructions file such as `AGENTS.md` or `CLAUDE.md`.

````markdown
Use `zazat PATH... [OPTIONS]` instead of grep to locate definitions in files
such as `.go`, `.py`, `.js`, `.ts`, and `.md`. It prints each definition with
its line range; read only the ranges you need. Each PATH is a directory, a
file, or `FILE:LINE` for the definition containing that line.

Options can be combined:

- `-k KIND[,KIND...]`: `function`, `method`, `type`, `field`, `constant`,
  `variable`, `heading`. Fields are listed only with `-k field` or `--in`.
- `--in TYPE`: members of the exact container, such as `File` or `Outer.Inner`.
- `--name 'REGEX'`: definitions with a matching name.
- `--grep 'REGEX'`: matching lines under their definitions, without bodies.
  To check whether definitions contain a token, use this instead of reading
  their bodies; answer from these lines when they are enough.
- `--body`, `--numbered-body`: source, without or with line numbers. If part
  of a body is omitted, read it from the file before editing.
- `--no-limit`: no output-size limit.

See `zazat --help` for other filters.
````

## Benchmark

Claude Code with `claude-sonnet-5-5` attempted 17 source-exploration tasks, with
5 runs per tool set for each task.

| Tools                     | Correct | Lenient | Calls | Input tokens | Wall time (s) | Cost (USD) |
| ------------------------- | ------: | ------: | ----: | -----------: | ------------: | ---------: |
| rg, grep                  |   74/85 |   76/85 |   485 |    5,346,309 |         1,537 |       4.10 |
| rg, grep, zazat `73aa28c` |   81/85 |   84/85 |   290 |    3,543,968 |           903 |       2.27 |

Lenient scoring also accepts case differences and unqualified method names when the bare name is unique in the ground truth.

These are totals over all tasks, including incorrect runs. When zazat was available,
the prompt included the snippet above. For each language, the geometric mean of
per-task median cost ratios (zazat versus rg/grep alone) was 0.48 to 0.82.
Both arms ran interleaved on Claude Code 2.1.352. This is a single model with few
repetitions per task. See the
[agent benchmark](https://github.com/cedar10bits/zazat/blob/main/bench/agent/README.md)
for methodology and reproduction steps.

## License

MIT. Release archives include `THIRD_PARTY_LICENSES`, which collects the licenses
of the dependencies and of Go itself.
