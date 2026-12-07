package extract

/*
#include <stdlib.h>

extern void ts_set_allocator(void *(*)(size_t), void *(*)(size_t, size_t), void *(*)(void *, size_t), void (*)(void *));
extern void *(*ts_current_malloc)(size_t);
extern void *(*ts_current_calloc)(size_t, size_t);
extern void *(*ts_current_realloc)(void *, size_t);
extern void (*ts_current_free)(void *);

static void use_libc_allocator(void) {
	ts_set_allocator(malloc, calloc, realloc, free);
}

static int uses_libc_allocator(void) {
	return ts_current_malloc == malloc && ts_current_calloc == calloc &&
		ts_current_realloc == realloc && ts_current_free == free;
}
*/
import "C"

// The default allocator routes every allocation through a Go callback,
// adding substantial overhead to tree-sitter parsing.
func init() {
	C.use_libc_allocator()
}

func usesLibcAllocator() bool {
	return C.uses_libc_allocator() != 0
}
