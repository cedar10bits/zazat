package cli

import (
	"slices"

	"github.com/cedar10bits/zazat/internal/definition"
)

type containerTracker struct {
	open []*definition.Definition
}

func (t *containerTracker) printed(d *definition.Definition) bool {
	for len(t.open) > 0 && t.open[len(t.open)-1].EndLine < d.StartLine {
		t.open = t.open[:len(t.open)-1]
	}
	found := false
	if d.Container != "" {
		for _, p := range slices.Backward(t.open) {
			if p.StartLine <= d.StartLine && p.EndLine >= d.EndLine &&
				(containerQualifiedName(p, d.Container) || d.Language == "markdown" && p.Name == d.Container) {
				found = true
				break
			}
		}
	}
	t.open = append(t.open, d)
	return found
}

func containerQualifiedName(d *definition.Definition, name string) bool {
	if d.Container == "" {
		return d.Name == name
	}
	n := len(d.Container)
	return len(name) == n+1+len(d.Name) && name[:n] == d.Container && name[n] == '.' && name[n+1:] == d.Name
}
