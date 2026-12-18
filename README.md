# zazat

zazat lists and searches source code definitions (functions, methods, types, fields,
constants, variables) and Markdown headings across directories. Coding agents and
people can find a definition and read only the range they need, reducing tool calls
and the amount of text read. Supported languages: Go, Python, TypeScript, JavaScript,
Markdown.

Inspired by [zat](https://github.com/bglgwyng/zat), a code outline viewer for LLM
coding agents. zazat is a separate Go program with its own parsers.

## Install

Download the archive for your OS and CPU from
[GitHub Releases](https://github.com/cedar10bits/zazat/releases), extract it,
and put `zazat` somewhere on your PATH.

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
  referenced by name from outside. A JS file wrapped entirely in an IIFE prints nothing.
- The output-size limit is 16000 bytes. A notice on stderr gives the `--skip N`
  that continues it. `--limit N` caps the number of definitions. `--no-limit` removes
  the output-size limit and the per-definition cap on `--grep` matches. It cannot
  be combined with `--limit`.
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
- For visibility, JS/TS `protected` counts as not exported, CommonJS `module.exports`
  does not mark top-level definitions as exported, Markdown headings are always
  exported, and a recognized Python `__all__` decides module-level visibility.

## Find by name

```sh
zazat internal --name '^Extract' -k function,method
```

- `--name` matches the name, `-Q` the qualified name (`Type.method`), and `--sig`
  the signature.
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
  per definition. `--no-limit` removes both limits.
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

- `--body` shares the output-size limit. A definition larger than it ends with a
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
  longer than `--max-columns`, when any were removed. `body_lines_omitted` counts
  the lines left out when a definition is larger than the output-size limit.
  Definitions past the output-size limit come without `body`.
- `matches` with `--grep`. `matches_omitted` counts matching lines left out by the
  output-size limit, and `text_bytes_omitted` in a match counts the bytes removed
  from its text.

`--no-signature` omits both `signature` and `declared_type`. Use `--no-limit` when
piping to `jq`.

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
- When the goal is locating a specific definition or getting a structural
  overview, outline first, then Read only the ranges you need. For `.cjs
  .cts .go .js .jsx .markdown .md .mjs .mts .py .pyi .ts .tsx`, search with
  `zazat`, which lists definitions with line ranges, in place of grep:
  `zazat [PATH[:LINE[-END]]...] [--in TYPE] [-k function,method,type,field,constant,variable,heading] [--name RE] [--sig RE] [--exported] [--max-depth N] [--body|--numbered-body|--grep RE] [--no-limit]`
  PATH is a file or directory (walked recursively; default `.`), and
  `PATH:LINE` returns the definition enclosing that line. `-k` takes a
  comma-separated list and `--in` an exact name; fields are listed only with
  `-k field`, or `--in` without `-k`. Narrow with `--name` when you know the
  definition's name, adding `--in` when you also know its container type. To
  find a token inside definitions, use `--grep` instead of printing their
  bodies. Answer from the `--grep` headers and matching lines when they are
  evidence enough; read the relevant range only when conditions or
  surrounding context are missing. When you need source, add `--body`
  (`--numbered-body` to cite lines) in the first query, and never copy its
  `... omitted` marker lines (docstrings and cut bodies, in any indent), or a
  line cut with a `[... N bytes omitted (--max-columns 0)]` marker, into an
  edit. Read `zazat --help` only when you need something the synopsis
  lacks. Skip this when the whole file must be read anyway.
````

## Benchmark

Source: the [agent benchmark](https://github.com/cedar10bits/zazat/blob/main/bench/agent/README.md) (with reproduction steps). Claude Code with `claude-sonnet-5-5` solved 17 source-exploration tasks, 5 runs each per tool set, with `zazat` usage described in the prompt when it was available. Measured on an Apple M2, started 2026-12-12. Corpora: Go 1.27.5 standard library, CPython v3.15.3 `Lib/`, the TypeScript v6.0.3 compiler, and rust-lang/book (`nostarch-third-printing`). A run is correct when its answer equals ground truth derived from a syntax tree (or a Markdown lexer) and the exit code is 0.

| Tools | Correct | Calls | Input tokens | Wall time (s) | Cost (USD) |
| --- | ---: | ---: | ---: | ---: | ---: |
| rg, grep | 75/85 | 477 | 5,598,986 | 2,157 | 5.96 |
| rg, grep, zazat `ccb9fb0` | 85/85 | 277 | 3,527,391 | 851 | 2.60 |

These are totals over all tasks, including incorrect runs. Per language, adding zazat cut the cost to about 0.5 to 0.7 of the rg/grep-only cost for all four corpora. This is a single model with few repetitions per task.

## License

MIT. Release archives include `THIRD_PARTY_LICENSES`, which collects the licenses
of the dependencies and of Go itself.
