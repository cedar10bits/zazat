package cli

import (
	"fmt"
	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/cedar10bits/zazat/internal/golang"
	"github.com/cedar10bits/zazat/internal/jsts"
	"github.com/cedar10bits/zazat/internal/markdown"
	"github.com/cedar10bits/zazat/internal/python"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// language is one grammar; name is the `language` output value. A language
// may span several rows when its extensions need different grammars.
type language struct {
	name         string
	exts         []string
	skipMinified bool
	new          func() definition.Extractor
}

// languages is the single extension table; it also decides which explicitly
// named files are supported.
var languages = []*language{
	{name: "go", exts: []string{".go"}, new: func() definition.Extractor { return golang.New() }},
	{name: "python", exts: []string{".py", ".pyi"}, new: func() definition.Extractor { return python.New() }},
	{name: "typescript", exts: []string{".ts", ".mts", ".cts"}, skipMinified: true, new: func() definition.Extractor { return jsts.NewTypeScript() }},
	{name: "typescript", exts: []string{".tsx"}, skipMinified: true, new: func() definition.Extractor { return jsts.NewTSX() }},
	{name: "javascript", exts: []string{".js", ".jsx", ".mjs", ".cjs"}, skipMinified: true, new: func() definition.Extractor { return jsts.NewJavaScript() }},
	{name: "markdown", exts: []string{".md", ".markdown"}, new: func() definition.Extractor { return markdown.New() }},
}

var languageAliases = map[string]string{"py": "python", "ts": "typescript", "js": "javascript", "md": "markdown"}

func languageNames() string {
	var names []string
	seen := map[string]bool{}
	for _, l := range languages {
		if seen[l.name] {
			continue
		}
		seen[l.name] = true
		var n strings.Builder
		n.WriteString(l.name)
		var aliases []string
		for alias, target := range languageAliases {
			if target == l.name {
				aliases = append(aliases, alias)
			}
		}
		sort.Strings(aliases)
		for _, alias := range aliases {
			n.WriteString(" (" + alias + ")")
		}
		names = append(names, n.String())
	}
	return strings.Join(names, ", ")
}

func parseLanguage(s string) (string, error) {
	if target, ok := languageAliases[s]; ok {
		return target, nil
	}
	for _, l := range languages {
		if l.name == s {
			return s, nil
		}
	}
	return "", fmt.Errorf("invalid language %q (valid: %s)", s, languageNames())
}

func languageFor(path string) *language {
	ext := filepath.Ext(path)
	for _, l := range languages {
		if slices.Contains(l.exts, ext) {
			return l
		}
	}
	return nil
}

func supported(path string) bool { return languageFor(path) != nil }
