package cli

import (
	"fmt"
	"math/rand"
	"sync/atomic"
	"testing"
	"time"
)

func TestOrdered(t *testing.T) {
	for _, tc := range []struct{ n, workers, window int }{
		{0, 4, 8},
		{3, 8, 16},
		{20, 8, 1},
		{100, 4, 13},
	} {
		t.Run(fmt.Sprint(tc), func(t *testing.T) {
			var emitted, started atomic.Int32
			ordered(tc.workers, tc.window, func(yield func(int)) {
				for i := range tc.n {
					yield(i)
				}
			}, func(worker, i int) int {
				if maxWorkers := min(tc.workers, tc.window); worker < 0 || worker >= maxWorkers {
					t.Errorf("worker index %d outside [0, %d)", worker, maxWorkers)
				}
				if inFlight := started.Add(1) - emitted.Load(); inFlight > int32(tc.window) {
					t.Errorf("%d jobs in flight, window %d", inFlight, tc.window)
				}
				time.Sleep(time.Duration(rand.Intn(100)) * time.Microsecond)
				return i
			}, func(i int) {
				if want := int(emitted.Add(1)) - 1; i != want {
					t.Errorf("emitted %d, want %d", i, want)
				}
			})
			if got := int(emitted.Load()); got != tc.n {
				t.Errorf("emitted %d jobs, want %d", got, tc.n)
			}
		})
	}
}

func TestOrderedSlowHead(t *testing.T) {
	const n, window = 12, 5
	later := make(chan int, n)
	releaseHead := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		next := 0
		ordered(2, window, func(yield func(int)) {
			for i := range n {
				yield(i)
			}
		}, func(_, i int) int {
			if i == 0 {
				<-releaseHead
			} else {
				later <- i
			}
			return i
		}, func(i int) {
			if i != next {
				t.Errorf("emitted %d, want %d", i, next)
			}
			next++
		})
		if next != n {
			t.Errorf("emitted %d jobs, want %d", next, n)
		}
	}()
	timeout := time.After(5 * time.Second)
	for range window - 1 {
		select {
		case i := <-later:
			if i >= window {
				t.Errorf("job %d started before the head finished", i)
			}
		case <-timeout:
			close(releaseHead)
			t.Fatal("jobs inside the window stalled behind the head")
		}
	}
	close(releaseHead)
	select {
	case <-done:
	case <-timeout:
		t.Fatal("ordered did not finish after releasing the head")
	}
}

func TestOrderedStreams(t *testing.T) {
	emitted := make(chan struct{})
	var got []int
	ordered(2, 4, func(yield func(int)) {
		yield(1)
		select {
		case <-emitted:
			yield(2)
		case <-time.After(5 * time.Second):
			t.Error("producer did not observe output before returning")
		}
	}, func(_, item int) int {
		return item
	}, func(item int) {
		got = append(got, item)
		if len(got) == 1 {
			close(emitted)
		}
	})
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Errorf("emitted %v, want [1 2]", got)
	}
}
