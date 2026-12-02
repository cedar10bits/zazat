package vars

import "fmt"

var A int

var B, C string

var D = 1

var E, F int = 1, 2

var (
	// G doc.
	G    = "g"
	H, I float64
	J    struct {
		X int
	}
	K = func() {
		type x int
	}
	_ = 1
	L []string
)

var _ fmt.Stringer = (*T)(nil)

var _, M = 1, 2

// N doc.
var N = map[string]int{
	"a": 1,
}

var (
	O int
)

var P, _ = f()
