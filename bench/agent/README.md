# Agent exploration cost

Measure differences in accuracy, tool calls, tokens, wall time, and cost when Claude Code solves the same source exploration tasks with and without zazat.

| Arm | Exploration tools |
| --- | --- |
| `r` | rg, grep |
| `zazat` | rg, grep, zazat `73aa28c` |

## Setup

Run the following in `bench/agent`. Install Go 1.27.5, Git, Bash, jq, Perl, rg, and the Claude Code CLI. Generating ground truth also requires Python 3.15.3 and Node.js.

```sh
./setup.sh
```

The following packages are also required to generate ground truth and run TypeScript tests. When they are missing, tests skip the corresponding checks.

```sh
npm install --prefix src/node --no-save --package-lock=false typescript@6.0.3 marked@18.4.1
```

`setup.sh` extracts the revision with `git archive` and builds `bin/zazat/zazat` with `go build`. Each corpus is an independent Git repository rooted at the subdirectory in the table.

| Destination | Corpus | Version | Subdirectory |
| --- | --- | --- | --- |
| `repos/go` | golang/go | `go1.27.5` | `src/` |
| `repos/py` | python/cpython | `v3.15.3` | `Lib/` |
| `repos/ts` | microsoft/TypeScript | `v6.0.3` | `src/compiler/` |
| `repos/md` | rust-lang/book | `nostarch-third-printing` | `src/` |

Set `GO_SRC` to use a local Go 1.27.5 `src/`. The published results used a local `src/` differing from the `go1.27.5` tag only in six generated `z*.go` files outside the tasks' scope. If all four corpora are already prepared, set `CORPUS_REPOS` to their parent directory containing `go`, `py`, `ts`, and `md` to use the tracked files at each HEAD.

## Running and reporting

```sh
./tests/run-test.sh
./drive.sh guide out
jq -s -f report.jq out/summary.jsonl
jq -s -f ratio.jq out/summary.jsonl
```

Each arm receives one warmup and five runs per task. Task order is shuffled on each repetition, and arm order alternates between the two permutations. Set `REPS` for repetitions, `MODEL` for the model (default `claude-sonnet-5-5`), `CLAUDE_BIN` for the CLI, and `REPOS_DIR` for the corpus parent directory. `run.sh` sets `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` to exclude the user's `CLAUDE.md` and `AGENTS.md` from trials.

`out/` contains per-trial `<arm>-<task>-<rep>.jsonl`, `.err` for stderr, `.time` for timing, exit status, and Claude Code version (`cc`), and `.ans` for answers. Warmups are in `out/warmup/`. Run the same command to resume after interruption. Run `./summarize.sh out` to repeat aggregation only. Scoring removes lines of four or more words ending in `. ! ? : ;` as explanatory prose, normalizes the answer, and requires the answer set to equal ground truth and the exit status to be 0.

Lenient scoring also accepts ASCII case differences and an unqualified method name matching exactly one ground-truth method's bare name. Every answer and ground-truth entry must match, and the exit status must be 0.

`summary.jsonl` records each trial for later analysis, including the Claude Code version in `cc`. `report.jq` and `ratio.jq` do not use `cc`, `turns`, `bash`, `read`, `grep`, `denied`, `cwrite`, `cread`, or `api_ms`.

`report.jq` reports strict and lenient correct counts and median metrics by task and arm; the lenient count is null for older summaries. `ratio.jq` reports the median over all trials by language and arm, and the geometric mean by language of ratios of per-task medians (zazat/r), rounded to two decimal places. Only tasks with positive medians in both arms enter the geometric mean.

`zz` counts zazat invocations in Bash commands.

## Tasks and ground truth

| ID | Scope | Find |
| --- | --- | --- |
| g1 | Under `net/http` | Functions and methods containing frame positions and a `select` |
| g2 | Directly under `crypto/tls` | Functions and methods whose names start with `read` |
| g3 | `runtime/runtime2.go` | `bool` fields of struct `g` |
| g4 | Directly under `net/http` | Functions and methods containing a `go` statement |
| g5 | Directly under `database/sql` | Functions and methods referencing `closemu` |
| p1 | `asyncio` | Functions and methods containing log positions and a `raise` |
| p2 | `asyncio` | Functions and methods whose names start with `_make` |
| p3 | `http` | Functions and methods using `headers` |
| p4 | `asyncio/base_events.py` | Members of `Server` |
| s1 | Three compiler files | Outermost functions containing frame positions |
| s2 | `moduleNameResolver.ts` | Functions referencing `onlyRecordFailures` |
| s3 | `types.ts` | Optional members of `SourceFile` |
| s4 | `parser.ts` | Non-nested functions whose names start with `parseType` |
| m1 | Chapter files | Innermost headings containing specified positions |
| m2 | Chapter files | Headings containing `Error` |
| m3 | Chapter files | Innermost headings containing lines with `trpl::` |
| m4 | Chapter files | Level 3 headings whose sections span at least 200 lines |

In `tasks/`, `.tmpl` files are prompt templates, `.txt` files are execution prompts, `.lines` files list positions for position-based tasks, and `.truth` files contain ground-truth sets. `truthgen/gen.sh` generates these using go/ast, Python ast, the TypeScript compiler API, and the marked lexer.

```sh
./truthgen/gen.sh --check
./truthgen/gen.sh
SEED=1 ./truthgen/gen.sh --repick
```

Ordinary regeneration preserves the specified positions. `--check` compares generated results with existing files. `--repick` redraws positions for g1, p1, s1, and m1. The default seed is 1.

## Results

The [published run](results/2026-12-18-guide/) interleaved both arms with one warmup per arm, using Claude Code 2.1.352 and zazat `73aa28c`. The zazat arm used `zazat-guide.txt`, whose usage text is the agent snippet in the top-level README. The reports are generated with:

```sh
d=results/2026-12-18-guide
jq -s -f report.jq "$d/summary.jsonl" > "$d/report.json"
jq -s -f ratio.jq "$d/summary.jsonl" > "$d/ratio.json"
```

All trials are scored on the final answer alone. The incorrect ones are:

| Arm | Task | Trials | Failure |
| --- | --- | ---: | --- |
| `r` | g4 | 2 | Misspelled `fileTransport.RoundTrip` |
| `r` | g5 | 2, 3 | Omitted `Conn.closemuRUnlockCondReleaseConn` |
| `r` | m4 | 1, 2 | Omitted `Enabling Recursive Types with Boxes` |
| `r` | p3 | 1 | Omitted the `CookieJar` qualifier from `make_cookies` |
| `r` | p3 | 3, 5 | Omitted `HTTPResponse._check_close` |
| `r` | s2 | 1, 3, 5 | Added 10 functions |
| `zazat` | m4 | 4 | Added `Ownership and Memory and Allocation` |
| `zazat` | p1 | 2 | Omitted the `BaseEventLoop` qualifier from `_check_thread` |
| `zazat` | p3 | 3 | Omitted the `CookieJar` qualifier from `make_cookies` |
| `zazat` | p3 | 5 | Omitted the `BaseHTTPRequestHandler` qualifier from `parse_request` |
