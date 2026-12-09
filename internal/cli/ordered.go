package cli

import "sync"

// ordered runs work concurrently with worker indexes below min(workers, window).
// It keeps at most window items in flight and calls emit on the caller goroutine
// in yield order. produce must call yield serially before returning.
func ordered[S, T any](workers, window int, produce func(yield func(S)), work func(worker int, item S) T, emit func(T)) {
	type job struct {
		index int
		item  S
	}
	type entry struct {
		value T
		ready bool
	}
	type completed struct {
		index int
		value T
	}
	jobs := make(chan job)
	slots := make(chan struct{}, window)
	results := make(chan completed, window)
	go func() {
		index := 0
		produce(func(item S) {
			slots <- struct{}{}
			jobs <- job{index, item}
			index++
		})
		close(jobs)
	}()

	var wg sync.WaitGroup
	for worker := range min(workers, window) {
		wg.Go(func() {
			for job := range jobs {
				results <- completed{job.index, work(worker, job.item)}
			}
		})
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	pending := make([]entry, window)
	next := 0
	for result := range results {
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
}
