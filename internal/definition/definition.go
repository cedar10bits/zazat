package definition

import (
	"errors"
	"fmt"
	"strings"
)

type Kind string

const (
	Function Kind = "function"
	Method   Kind = "method"
	Type     Kind = "type"
	Field    Kind = "field"
	Constant Kind = "constant"
	Variable Kind = "variable"
	Heading  Kind = "heading"
)

// Kinds lists every valid kind; it is the single source of valid kind values.
var Kinds = []Kind{Function, Method, Type, Field, Constant, Variable, Heading}

func KindNames() string {
	names := make([]string, len(Kinds))
	for i, k := range Kinds {
		names[i] = string(k)
	}
	return strings.Join(names, ", ")
}

func ParseKind(s string) (Kind, error) {
	for _, k := range Kinds {
		if string(k) == s {
			return k, nil
		}
	}
	return "", fmt.Errorf("invalid kind %q (valid: %s)", s, KindNames())
}

// LineRange is a 1-based inclusive range of source lines.
type LineRange struct{ Start, End int }

// Definition is one source definition. An empty Container means no container
// (null); an empty DeclaredType means the definition has no type annotation.
type Definition struct {
	Kind      Kind
	Subkind   string
	Name      string
	Container string
	// ContainerImplied reports that text output need not show Container because
	// Signature or the file's structure identifies it; JSON and filtering are unaffected.
	ContainerImplied bool
	Signature        string
	DeclaredType     string
	Exported         bool
	Language         string
	Path             string
	StartLine        int
	EndLine          int
	// DocStartLine is StartLine extended back over the leading doc comment, if any.
	DocStartLine int
	// Docstrings are 1-based inclusive ranges within the definition after StartLine,
	// sorted by Start and non-overlapping; --body replaces them unless --doc is set.
	Docstrings []LineRange
}

func (d Definition) QualifiedName() string {
	if d.Container == "" {
		return d.Name
	}
	return d.Container + "." + d.Name
}

// ErrSyntax reports syntax errors. The returned definitions may be incomplete.
var ErrSyntax = errors.New("syntax errors")

// ScratchSourceLimit is the maximum input size in bytes for retaining scratch after use.
const ScratchSourceLimit = 1 << 20

// Extractor returns the definitions of one file, ordered by StartLine and then
// by the position of the name. A syntax-error file yields its recovered
// definitions together with ErrSyntax. The caller owns the returned slice and
// may modify it. Definitions remain valid after subsequent calls and changes
// to src. Calls on a single Extractor must not overlap.
type Extractor interface {
	Extract(path string, src []byte) ([]Definition, error)
}
