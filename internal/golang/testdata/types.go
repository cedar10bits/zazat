package types

import "fmt"

// Kind doc.
type Kind int

type Alias = map[string]int

type GA[T any] = []T

type Plain struct{}

// Doc for Config.
//
//go:generate echo
type Config struct {
	// Name doc.
	Name string `json:"name"`
	A, B int
	_    int
	*Embedded
	pkg.Other
	List[string]
	*other.Generic[int, string] `tag:"x"`
	fmt.Stringer
	Multi struct {
		Inner int
	}
	One struct{ x int }
	f   func(int) error // trailing
	ch  chan<- int
	m   map[string][]int
}

type (
	// Reader doc.
	Reader interface {
		fmt.Stringer
		~int | ~string
		// Read doc.
		Read(p []byte) (n int, err error)
		close()
	}
	Fn func(int) error
	P  *Plain
	Z  struct{}
)

type Number interface {
	~int | ~int64
}

type G[K comparable, V any] interface {
	Get(k K) V
}

type Empty interface{}

type Wrapper struct {
	Var struct {
		A int
	}
}

type Fancy[T interface{ ~int }] struct{ x T }

var Anon struct {
	X int
}

type Q1 int; type Q2 int

type Impl = struct {
	V int
}
