package pool

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestWorkerPoolStopDrainsAcceptedTasks(t *testing.T) {
	p := NewWorkerPool(2)
	var completed atomic.Int64
	for i := 0; i < 50; i++ {
		p.Submit(func() { completed.Add(1) })
	}
	p.Stop()
	p.Stop()
	p.Submit(func() { t.Error("task ran after Stop") })
	if got := completed.Load(); got != 50 {
		t.Fatalf("executed %d of 50 accepted tasks", got)
	}
}

func TestWorkerPoolConcurrentSubmitStop(t *testing.T) {
	for iteration := 0; iteration < 20; iteration++ {
		p := NewWorkerPool(1)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < 30; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				for j := 0; j < 20; j++ {
					p.Submit(func() {})
				}
			}()
		}
		for i := 0; i < 3; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); <-start; p.Stop() }()
		}
		close(start)
		wg.Wait()
	}
}

func TestWorkerPoolInvalidSizeAndNilTask(t *testing.T) {
	for _, size := range []int{0, -1} {
		p := NewWorkerPool(size)
		var ran atomic.Bool
		p.Submit(nil)
		p.Submit(func() { ran.Store(true) })
		p.Stop()
		if !ran.Load() {
			t.Fatalf("pool size %d did not run work", size)
		}
	}
}
