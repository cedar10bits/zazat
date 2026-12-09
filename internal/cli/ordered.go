package cli

import "sync"

// ordered runs work concurrently with worker indexes below min(n, workers, window).
// It keeps at most window items in flight and calls emit on the caller goroutine
// in index order.
func ordered[T any](n, workers, window int, work func(worker, i int) T, emit func(T)) {
	if n == 0 {
		return
	}
	window = min(window, n)
	type entry struct {
		value T
		ready bool
	}
	type completed struct {
		index int
		value T
	}
	jobs := make(chan int)
	slots := make(chan struct{}, window)
	results := make(chan completed, window)
	go func() {
		for i := range n {
			slots <- struct{}{}
			jobs <- i
		}
		close(jobs)
	}()

	var wg sync.WaitGroup
	for worker := range min(workers, window) {
		wg.Go(func() {
			for i := range jobs {
				results <- completed{i, work(worker, i)}
			}
		})
	}

	pending := make([]entry, window)
	next := 0
	for range n {
		result := <-results
		// A slot stays reserved until its result is emitted, so indexes cannot collide.
		pending[result.index%window] = entry{result.value, true}
		for pending[next%window].ready {
			slot := &pending[next%window]
			emit(slot.value)
			*slot = entry{}
			next++
			<-slots
		}
	}
	wg.Wait()
}
