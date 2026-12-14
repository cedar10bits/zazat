package cli

import (
	"bytes"
	"fmt"
	"github.com/cedar10bits/zazat/internal/walk"
	"regexp"
	"slices"
	"sort"
	"strings"
)

func sortedUnique(items []string) []string {
	sorted := append([]string(nil), items...)
	sort.Strings(sorted)
	return slices.Compact(sorted)
}

func joinMore(items []string) string {
	const shown = 3
	if len(items) <= shown {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s (+%d more)", strings.Join(items[:shown], ", "), len(items)-shown)
}

type namedContainers struct {
	name       string
	containers map[string]struct{}
}

type ambiguityTracker struct {
	byName    map[string]namedContainers
	ambiguous namedContainers
}

func newAmbiguityTracker(opts *options) ambiguityTracker {
	var tracker ambiguityTracker
	if opts.name != nil && opts.in == "" && opts.qualified == nil {
		tracker.byName = make(map[string]namedContainers)
	}
	return tracker
}

func (a *ambiguityTracker) add(defs []result) {
	if a.byName == nil {
		return
	}
	for _, d := range defs {
		if d.Container == "" {
			continue
		}
		entry, ok := a.byName[d.Name]
		if !ok {
			entry = namedContainers{strings.Clone(d.Name), make(map[string]struct{})}
			a.byName[entry.name] = entry
		}
		if _, exists := entry.containers[d.Container]; exists {
			continue
		}
		entry.containers[strings.Clone(d.Container)] = struct{}{}
		if len(entry.containers) == 2 {
			if a.ambiguous.containers != nil {
				a.byName = nil
				a.ambiguous = namedContainers{}
				return
			}
			a.ambiguous = entry
		}
	}
}

func (a *ambiguityTracker) notice() string {
	containers := a.ambiguous.containers
	if containers == nil {
		return ""
	}
	found := make([]string, 0, len(containers))
	for container := range containers {
		found = append(found, container)
	}
	sort.Strings(found)
	return fmt.Sprintf("zazat: %s is defined in %d containers: %s; add --in TYPE to pick one", a.ambiguous.name, len(found), joinMore(found))
}

type outcome struct {
	total, shown, capped, cut  int
	clipped                    int
	opts                       *options
	grepBodyNotice, fieldsHint bool
	ambiguity                  string
}

func argErrorLines(cwd string, errs []*walk.ArgError) []string {
	var lines []string
	missing := false
	for _, e := range errs {
		arg := displayPath(cwd, e.Arg)
		if e.Input != "" {
			arg = e.Input
		}
		lines = append(lines, fmt.Sprintf("zazat: %s: %v", arg, e.Err))
		missing = missing || e.Missing
	}
	if missing {
		lines = append(lines, "zazat: to search by name, use --name REGEX")
	}
	return lines
}

func notices(o outcome, res scanResult, cwd string) []string {
	grepBodyNotice, total, shown, capped, cut, opts, ambiguity, fieldsHint := o.grepBodyNotice, o.total, o.shown, o.capped, o.cut, o.opts, o.ambiguity, o.fieldsHint
	res.syntax = append([]string(nil), res.syntax...)
	res.notices = append([]lineNotice(nil), res.notices...)
	res.rangeErrors = append([]lineRangeError(nil), res.rangeErrors...)
	res.errs = append([]error(nil), res.errs...)
	var out bytes.Buffer
	if grepBodyNotice {
		fmt.Fprintln(&out, "zazat: --grep prints matching lines, not bodies; use PATH:LINE --body for whole bodies")
	}

	switch {
	case exitCode(total, res) == 1:
		if opts.grep != nil {
			fmt.Fprintln(&out, "zazat: no definitions with matching lines")
		} else {
			fmt.Fprintln(&out, "zazat: no definitions found")
		}
	case total > shown:
		notice := "zazat: showing %d of %d definitions (%d omitted); narrow with PATH, --kind or --name, raise with --limit N, or use --no-limit"
		if fieldsHint {
			notice += " (fields need -k field)"
		}
		fmt.Fprintf(&out, notice+"\n", shown, total, total-shown)
	}
	if capped > 0 {
		fmt.Fprintf(&out, "zazat: matching lines cut at %d per definition; %d definitions shown without all matching lines; use a narrower --grep, PATH:LINE --body for a whole definition, or --no-limit\n", defaultMatchLimit, capped)
	}
	switch {
	case cut == 0:
	case opts.grep != nil:
		fmt.Fprintf(&out, "zazat: matching lines cut at %d lines; %d definitions shown without all matching lines; narrow with PATH, --kind, --name or --grep, or use --no-limit\n", defaultBodyLimit, cut)
	default:
		fmt.Fprintf(&out, "zazat: bodies cut at %d lines; %d definitions shown without full body; narrow with PATH, --kind or --name, or use --no-limit\n", defaultBodyLimit, cut)
	}
	if o.clipped > 0 {
		noun := "lines"
		if o.clipped == 1 {
			noun = "line"
		}
		fmt.Fprintf(&out, "zazat: lines cut at %d bytes; %d %s shown without full text; use PATH:LINE --body --no-limit for full lines\n", defaultLineBytes, o.clipped, noun)
	}
	switch {
	case opts.in != "" && total == 0 && !res.inExists && len(res.inMembers) > 0:
		members := sortedUnique(res.inMembers)
		fmt.Fprintf(&out, "zazat: --in takes an exact container type; %s is a member of %s; use --name '^%s$'\n", opts.in, joinMore(members), regexp.QuoteMeta(opts.in))
	case ambiguity != "":
		fmt.Fprintln(&out, ambiguity)
	}
	if n := len(res.syntax); n > 0 {
		sort.Strings(res.syntax)
		noun := "files"
		if n == 1 {
			noun = "file"
		}
		fmt.Fprintf(&out, "zazat: warning: syntax errors in %d %s; results may be incomplete: %s\n", n, noun, joinMore(res.syntax))
	}
	if n := len(res.minified); n > 0 {
		paths := append([]string(nil), res.minified...)
		sort.Strings(paths)
		noun := "files"
		if n == 1 {
			noun = "file"
		}
		fmt.Fprintf(&out, "zazat: skipped %d minified %s; use --include-minified to search them: %s\n", n, noun, joinMore(paths))
	}
	sort.Slice(res.notices, func(i, j int) bool {
		if res.notices[i].path != res.notices[j].path {
			return res.notices[i].path < res.notices[j].path
		}
		if res.notices[i].lines.Start != res.notices[j].lines.Start {
			return res.notices[i].lines.Start < res.notices[j].lines.Start
		}
		return res.notices[i].lines.End < res.notices[j].lines.End
	})
	for i, n := range res.notices {
		if i == 0 || n != res.notices[i-1] {
			location := fmt.Sprintf("%s:%d", n.path, n.lines.Start)
			if n.lines.End != n.lines.Start {
				location += fmt.Sprintf("-%d", n.lines.End)
			}
			fmt.Fprintf(&out, "zazat: %s: no enclosing definition\n", location)
		}
	}
	sort.Slice(res.rangeErrors, func(i, j int) bool {
		if res.rangeErrors[i].path != res.rangeErrors[j].path {
			return res.rangeErrors[i].path < res.rangeErrors[j].path
		}
		return res.rangeErrors[i].line < res.rangeErrors[j].line
	})
	for _, e := range res.rangeErrors {
		fmt.Fprintf(&out, "zazat: %s:%d: line out of range (file has %d lines)\n", e.path, e.line, e.count)
	}
	sort.Slice(res.errs, func(i, j int) bool { return displayError(cwd, res.errs[i]) < displayError(cwd, res.errs[j]) })
	for _, e := range res.errs {
		fmt.Fprintf(&out, "zazat: %s\n", displayError(cwd, e))
	}

	if out.Len() == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}
