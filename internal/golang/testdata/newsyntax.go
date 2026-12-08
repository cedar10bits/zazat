package newsyntax

type Rand struct{}
type Pair[K comparable, V any] struct{}

// N returns a value of type T.
func (r *Rand) N[T any]() T {
	var zero T
	return zero
}

func (p Pair[K, V]) Map[T any](f func(V) T) T {
	var value V
	return f(value)
}

func (r *Rand) unexported[T, U any](x T, y U) {}

var Ptr = new(42)

func Alloc() *int { return new(1 + 2) }
