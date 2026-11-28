package cron

import (
	"io"
	"log"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func appendingJob(slice *[]int, value int) Job {
	var m sync.Mutex
	return FuncJob(func() {
		m.Lock()
		*slice = append(*slice, value)
		m.Unlock()
	})
}

func appendingWrapper(slice *[]int, value int) JobWrapper {
	return func(j Job) Job {
		return FuncJob(func() {
			appendingJob(slice, value).Run()
			j.Run()
		})
	}
}

func TestChain(t *testing.T) {
	var nums []int
	var (
		append1 = appendingWrapper(&nums, 1)
		append2 = appendingWrapper(&nums, 2)
		append3 = appendingWrapper(&nums, 3)
		append4 = appendingJob(&nums, 4)
	)
	NewChain(append1, append2, append3).Then(append4).Run()
	if !reflect.DeepEqual(nums, []int{1, 2, 3, 4}) {
		t.Error("unexpected order of calls:", nums)
	}
}

func TestChainRecover(t *testing.T) {
	panickingJob := FuncJob(func() {
		panic("panickingJob panics")
	})

	t.Run("panic exits job by default", func(t *testing.T) {
		defer func() {
			if err := recover(); err == nil {
				t.Errorf("panic expected, but none received")
			}
		}()
		NewChain().Then(panickingJob).
			Run()
	})

	t.Run("Recovering JobWrapper recovers", func(t *testing.T) {
		NewChain(Recover(PrintfLogger(log.New(io.Discard, "", 0)))).
			Then(panickingJob).
			Run()
	})

	t.Run("composed with the *IfStillRunning wrappers", func(t *testing.T) {
		calls := 0
		job := NewChain(Recover(DiscardLogger), DelayIfStillRunning(DiscardLogger), SkipIfStillRunning(DiscardLogger)).Then(FuncJob(func() {
			calls++
			panic("job panicked")
		}))
		job.Run()
		job.Run()
		if calls != 2 {
			t.Errorf("job ran %d times after recovery, want 2", calls)
		}
	})
}

func TestChainDelayIfStillRunning(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var active atomic.Int32
	var overlap atomic.Bool
	job := DelayIfStillRunning(DiscardLogger)(FuncJob(func() {
		if active.Add(1) != 1 {
			overlap.Store(true)
		}
		started <- struct{}{}
		<-release
		active.Add(-1)
	}))

	var runs sync.WaitGroup
	runs.Go(job.Run)
	<-started
	// Signal the second attempt while the first job is held. Whether it has
	// reached the wrapper lock before release depends on goroutine scheduling.
	attempting := make(chan struct{})
	runs.Go(func() {
		close(attempting)
		job.Run()
	})
	<-attempting
	close(release)
	runs.Wait()
	if overlap.Load() || len(started) != 1 {
		t.Fatal("expected both invocations to run serially")
	}
}

func TestChainSkipIfStillRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		chain := NewChain(SkipIfStillRunning(DiscardLogger))
		var first, second atomic.Int32
		blockingJob := func(calls *atomic.Int32) Job {
			return chain.Then(FuncJob(func() {
				calls.Add(1)
				<-release
			}))
		}
		a, b := blockingJob(&first), blockingJob(&second)
		go a.Run()
		go b.Run()
		synctest.Wait()
		for range 10 {
			go a.Run()
			go b.Run()
		}
		synctest.Wait()
		close(release)
		synctest.Wait()
		if first.Load() != 1 || second.Load() != 1 {
			t.Fatalf("overlapping invocations ran %d and %d times, want 1 each", first.Load(), second.Load())
		}
		a.Run()
		b.Run()
		if first.Load() != 2 || second.Load() != 2 {
			t.Errorf("after completion jobs ran %d and %d times, want 2 each", first.Load(), second.Load())
		}
	})
}
