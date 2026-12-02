package consts

type Kind int

// Kinds.
const (
	// A doc.
	A Kind = iota // trailing
	B
	C, D = 1, "x"
	E, F
	_
	G = iota * 2
	H
)

const E1 = -1

const Pi float64 = 3.14

const (
	One, Two    = 1, 2
	Three, Four = 3
)

const Name, Version = "zazat", `1`

const Multi = `a
b`

const Ref = Other

const (
	X    = 'x'
	Y    = 1 + 2
	Z    = true
	N    = nil
	Imag = 2i
	Plus = +5
	S    = "a" + "b"
)
