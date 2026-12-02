package funcs

import "fmt"

// Add adds.
func Add(a, b int) int { return a + b }

func helper() {
	type localType struct{ x int }
	const localConst = 1
	var localVar int
	_ = fmt.Sprint(localType{}, localConst, localVar)
}

// Multi is declared over several lines.
//
//go:noinline
func Multi(
	a int,
	b string,
) (
	n int,
	err error,
) {
	return 0, nil
}

func init() {}

func main() {}

func _() {}

// Detached comment.

func Detached[T any, U ~[]T](x T, f func(struct {
	A int
}) interface {
	M()
}) {
}

func NoBody(x int) string

/* block doc */
func Block() {}

var trailing int     // trailing comment
func AfterTrailing() {}

func Lit() {
	f := func() {
		var inner int
		_ = inner
	}
	f()
}
