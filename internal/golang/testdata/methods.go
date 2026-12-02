package methods

type T[K comparable, V any] struct{}

type S struct{}

// Get returns.
func (t *T[K, V]) Get(k K) V {
	var zero V
	return zero
}

func (T[K, V]) Pure() {}

func (s S) value() int { return 0 }

func (s *S) Ptr() {}

func (s (S)) Paren() {}

func (s *(S)) ParenPtr() {}

func (*S) Anon() {}

func (s *S) Many(
	a int,
	b ...string,
) error {
	return nil
}

func (pkgT) Unknown() {}

func () NoRecv() {}

func (x []int) Bad() {}
