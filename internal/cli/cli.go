// Package cli implements the zazat command line.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/walk"
)

var version string

func resolveVersion(injected string, info *debug.BuildInfo, ok bool) string {
	if injected != "" {
		return injected
	}
	if ok && info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "(devel)"
}

const (
	outputBudget            = 16000
	minMatchesPerDefinition = 10
	defaultMaxColumns       = 1000
)

func helpText() string {
	return `zazat - list and search source definitions

Usage: zazat [PATH[:LINE[-END]]...] [OPTIONS]

PATH is a file or directory (default "."); append :LINE[-END] to select a range.
Directories are walked recursively, skipping hidden entries, symlinks, .gitignore matches (--no-ignore disables) and minified JavaScript and TypeScript; name a symlink as PATH to follow it.
Output is one definition per line:
  path:start-end  [container] signature
For one file PATH, the path is omitted; a one-line definition uses start only.
start is the declaration line (decorators included); --doc moves it to the doc comment.
Container is omitted if absent, already printed, or known from --in or the signature.
Text output stops at ` + strconv.Itoa(outputBudget) + ` bytes of stdout; the stderr notice gives the --skip N that continues it.
Definitions inside function bodies are omitted: they cannot be referenced by name from outside.
Exit status: 0 found, 1 no match, 2 error; an unreadable file or directory met during a walk exits 2 after printing the other results.

Filters:
  -k, --kind LIST        filter by kind, comma-separated: ` + definition.KindNames() + `
                         fields are hidden by default; use -k field
      --sig REGEX        regexp matched against the signature
      --name REGEX       regexp matched against the name
  -Q, --qualified REGEX  regexp matched against the qualified name (Type.method)
      --in TYPE          exact container type, e.g. User or Outer.Inner; shows all kinds unless -k is set
  -i, --ignore-case      make --name, -Q, --sig and --grep case-insensitive
  -F, --fixed-strings    treat --name, -Q, --sig and --grep patterns as literal strings
  -w, --word-regexp      match --name, -Q, --sig and --grep patterns only at word boundaries
      --exported         only exported definitions
      --unexported       only definitions that are not exported (with --exported: exit 2)
                         JS/TS protected counts as not exported; CommonJS module.exports is not used,
                         so CommonJS top-level definitions all match; Markdown headings never match;
                         Python __all__ decides module-level visibility
      --lang LIST        filter by language, comma-separated: ` + languageNames() + `

Walk:
  -g, --glob GLOB        glob matched against paths relative to each PATH; '!...' excludes (repeatable)
      --max-depth N      maximum depth (1: direct children only)
      --hidden           also walk hidden files and directories (.git is always skipped)
      --no-ignore        do not apply .gitignore or .git/info/exclude (--hidden is separate)
      --include-minified also parse minified JavaScript and TypeScript (lines averaging 1000+ bytes)
                         explicitly named files bypass this minified check

Output:
      --json             JSON Lines output without an output budget or per-definition match cap
                         --limit, --skip and --max-columns still apply
      --no-signature     show kind and qualified name without the signature
      --doc              start ranges at the leading doc comment and print docstrings in full
      --body             print each definition's source below its line
      --numbered-body    print each definition's source with line numbers (implies --body)
      --grep REGEX       print matching source lines, numbered, under their innermost definition
                         (` + strconv.Itoa(minMatchesPerDefinition) + `+ lines per definition, shared fairly within the output budget;
                         lines outside every listed definition are not printed)
                         Body flags are ignored with a notice
      --max-columns N    cut body and matching lines to N bytes when that, marker included, shortens them (default ` + strconv.Itoa(defaultMaxColumns) + `; 0 disables)

Paging:
      --limit N          maximum number of definitions, 1 or more
      --skip N           skip the first N definitions (continue a cut output)
      --no-limit         remove the ` + strconv.Itoa(outputBudget) + `-byte output budget and the per-definition cap (not --max-columns); redundant with --json

Other:
  -h, --help             show this help
      --version          show the version

Examples:
  zazat cli.go:120 --body                    definition containing line 120
  zazat src/ --grep 'ctx\.Done'               definitions using ctx.Done, with matching lines
  zazat --in User -k method                   methods of type User
  zazat -k function --name '^Parse' --body .  functions starting with Parse, with source
`
}

// Run executes zazat and returns its exit code. cwd must be an absolute path.
func Run(args []string, cwd string, stdout, stderr io.Writer) int {
	cfg, err := parseConfig(args)
	if errors.Is(err, pflag.ErrHelp) {
		fmt.Fprint(stdout, helpText())
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "zazat: %v\n", err)
		return 2
	}
	if cfg.showVersion {
		info, ok := debug.ReadBuildInfo()
		fmt.Fprintf(stdout, "zazat %s\n", resolveVersion(version, info, ok))
		return 0
	}
	return execute(cfg, cwd, stdout, stderr)
}

func execute(cfg config, cwd string, stdout, stderr io.Writer) int {
	plan, argErrs := walk.Prepare(cwd, cfg.args, supported)
	if argErrs != nil {
		for _, line := range argErrorLines(cwd, argErrs) {
			fmt.Fprintln(stderr, line)
		}
		return 2
	}
	cfg.format.omitPath = len(cfg.args) == 1 && plan.SingleFile()
	out := bufio.NewWriter(stdout)
	sink := newSink(out, cfg)
	ambiguity := newAmbiguityTracker(cfg.opts)
	o := outcome{opts: cfg.opts, grepBodyNotice: cfg.grepBodyNotice, fieldsHint: cfg.fieldsHint, skip: cfg.skip, limit: cfg.limit, budget: cfg.budget, maxColumns: cfg.maxColumns}
	passed := 0
	res := scan(plan, cwd, cfg.opts, cfg.filter, func(defs []result, src []byte) {
		o.total += len(defs)
		ambiguity.add(defs)
		skipped := min(len(defs), max(cfg.skip-(o.total-len(defs)), 0))
		defs = defs[skipped:]
		if cfg.limit > 0 && len(defs) > cfg.limit-passed {
			defs = defs[:cfg.limit-passed]
			o.limitCut = true
		}
		if len(defs) > 0 {
			passed += len(defs)
			sink.write(defs, src)
		}
	})
	sink.finish()
	o.ambiguity = ambiguity.notice()
	o.outputStats = sink.summary()
	o.limitCut = o.limitCut && o.shown == passed
	o.omitPath = cfg.format.omitPath
	o.json = cfg.jsonOutput
	o.passed = passed
	o.next = cfg.skip + passed
	if o.cutAt > 0 {
		o.next = cfg.skip + o.cutAt - 1
	}
	if err := out.Flush(); err != nil {
		fmt.Fprintf(stderr, "zazat: write: %v\n", err)
		return 2
	}
	for _, line := range notices(o, res, cwd) {
		fmt.Fprintln(stderr, line)
	}
	return exitCode(o.total-o.skip, res)
}

// exitCode takes the number of definitions left after --skip.
func exitCode(remaining int, res scanResult) int {
	if len(res.errs) > 0 || len(res.rangeErrors) > 0 {
		return 2
	}
	if remaining <= 0 {
		return 1
	}
	return 0
}

func displayError(cwd string, err error) string {
	if pe, ok := errors.AsType[*os.PathError](err); ok {
		formatted := *pe
		formatted.Path = displayPath(cwd, pe.Path)
		return strings.Replace(err.Error(), pe.Error(), formatted.Error(), 1)
	}
	return err.Error()
}

func displayPath(cwd, abs string) string {
	rel, err := filepath.Rel(cwd, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}
