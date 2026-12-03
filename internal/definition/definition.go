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
	// ContainerInSignature reports whether Signature identifies Container.
	ContainerInSignature bool
	Signature            string
	DeclaredType         string
	Exported             bool
	Language             string
	Path                 string
	StartLine            int
	EndLine              int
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

// ErrSyntax accompanies a non-empty result when the parser had to recover
// from syntax errors; the returned definitions may be incomplete.
var ErrSyntax = errors.New("syntax errors")

// Extractor returns the definitions of one file, ordered by StartLine and then
// by the position of the name. A syntax-error file yields its recovered
// definitions together with ErrSyntax.
type Extractor interface {
	Extract(path string, src []byte) ([]Definition, error)
}
