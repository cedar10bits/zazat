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
			ordered(tc.n, tc.workers, tc.window, func(worker, i int) int {
				if worker < 0 || worker >= tc.workers {
					t.Errorf("worker index %d outside [0, %d)", worker, tc.workers)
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
		ordered(n, 2, window, func(_, i int) int {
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
