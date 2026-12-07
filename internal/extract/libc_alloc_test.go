package extract

import "testing"

func TestUsesLibcAllocator(t *testing.T) {
	if !usesLibcAllocator() {
		t.Fatal("tree-sitter is not using the libc allocator")
	}
}
