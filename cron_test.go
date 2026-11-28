package cron

import (
	"bytes"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Many tests schedule a job for every second, and then wait at most a second
// for it to run.  This amount is just slightly larger than 1 second to
// compensate for a few milliseconds of runtime.
const jobTimeout = 1*time.Second + 50*time.Millisecond

func TestScheduleWithMinimumJitter(t *testing.T) {
	c := New()
	id := c.ScheduleWithJitter(Every(time.Second), FuncJob(func() {}), math.MinInt64)
	if got := c.Entry(id).Jitter; got != math.MaxInt64 {
		t.Errorf("entry jitter = %v, want %v", got, time.Duration(math.MaxInt64))
	}
}

type scheduleFunc func(time.Time) time.Time

func (f scheduleFunc) Next(t time.Time) time.Time { return f(t) }

func TestJitterSchedulesFromWakeTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var from time.Time
		schedule := scheduleFunc(func(now time.Time) time.Time {
			from = now
			return now.Truncate(time.Minute).Add(time.Minute)
		})
		c := New()
		const jitter = 2 * time.Minute
		id := c.ScheduleWithJitter(schedule, FuncJob(func() {}), jitter)
		c.Start()
		defer c.Stop()

		firstRun := c.Entry(id).Next
		time.Sleep(time.Until(firstRun))
		synctest.Wait()
		if !from.Equal(firstRun) {
			t.Errorf("next activation calculated from %v, want %v", from, firstRun)
		}
		base := firstRun.Truncate(time.Minute).Add(time.Minute)
		if next := c.Entry(id).Next; next.Before(base) || !next.Before(base.Add(jitter)) {
			t.Errorf("next run %v, want in [%v, %v)", next, base, base.Add(jitter))
		}
	})
}

type syncWriter struct {
	wr bytes.Buffer
	m  sync.Mutex
}

func (sw *syncWriter) Write(data []byte) (n int, err error) {
	sw.m.Lock()
	n, err = sw.wr.Write(data)
	sw.m.Unlock()
	return
}

func (sw *syncWriter) String() string {
	sw.m.Lock()
	defer sw.m.Unlock()
	return sw.wr.String()
}

func newBufLogger(sw *syncWriter) Logger {
	return PrintfLogger(log.New(sw, "", log.LstdFlags))
}

func TestFuncPanicRecovery(t *testing.T) {
	t.Parallel()

	var buf syncWriter
	cron := New(WithParser(secondParser),
		WithChain(Recover(newBufLogger(&buf))))
	cron.Start()
	defer cron.Stop()
	cron.AddFunc("* * * * * ?", func() {
		panic("YOLO")
	})

	time.Sleep(jobTimeout)
	if !strings.Contains(buf.String(), "YOLO") {
		t.Error("expected a panic to be logged, got none")
	}
}

type DummyJob struct{}

func (d DummyJob) Run() {
	panic("YOLO")
}

func TestJobPanicRecovery(t *testing.T) {
	t.Parallel()

	var job DummyJob

	var buf syncWriter
	cron := New(WithParser(secondParser),
		WithChain(Recover(newBufLogger(&buf))))
	cron.Start()
	defer cron.Stop()
	cron.AddJob("* * * * * ?", job)

	time.Sleep(jobTimeout)
	if !strings.Contains(buf.String(), "YOLO") {
		t.Error("expected a panic to be logged, got none")
	}
}

// Start and stop cron with no entries.
func TestNoEntries(t *testing.T) {
	cron := newWithSeconds()
	cron.Start()

	select {
	case <-time.After(jobTimeout):
		t.Fatal("expected cron will be stopped immediately")
	case <-stop(cron):
	}
}

// Start, stop, then add an entry. Verify entry doesn't run.
func TestStopCausesJobsToNotRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var ran atomic.Bool

		cron := newWithSeconds()
		cron.Start()
		cron.Stop()
		cron.AddFunc("* * * * * ?", func() { ran.Store(true) })

		time.Sleep(time.Second)
		synctest.Wait()
		if ran.Load() {
			t.Error("unexpected job invocation")
		}
	})
}

// Add a job, start cron, expect it runs.
func TestAddBeforeRunning(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	cron.AddFunc("* * * * * ?", func() { wg.Done() })
	cron.Start()
	defer cron.Stop()

	// Give cron 2 seconds to run our job (which is always activated).
	select {
	case <-time.After(jobTimeout):
		t.Fatal("expected job runs")
	case <-wait(wg):
	}
}

// Start cron, add a job, expect it runs.
func TestAddWhileRunning(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	cron.Start()
	defer cron.Stop()
	cron.AddFunc("* * * * * ?", func() { wg.Done() })

	select {
	case <-time.After(jobTimeout):
		t.Fatal("expected job runs")
	case <-wait(wg):
	}
}

// Test for #34. Adding a job after calling start results in multiple job invocations
func TestAddWhileRunningWithDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cron := newWithSeconds()
		cron.Start()
		defer cron.Stop()
		time.Sleep(5 * time.Second)
		var calls atomic.Int64
		cron.AddFunc("* * * * * *", func() { calls.Add(1) })

		time.Sleep(time.Second)
		synctest.Wait()
		if got := calls.Load(); got != 1 {
			t.Errorf("called %d times, expected 1\n", got)
		}
	})
}

// Add a job, remove a job, start cron, expect nothing runs.
func TestRemoveBeforeRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var ran atomic.Bool

		cron := newWithSeconds()
		id, _ := cron.AddFunc("* * * * * ?", func() { ran.Store(true) })
		cron.Remove(id)
		cron.Start()
		defer cron.Stop()

		time.Sleep(time.Second)
		synctest.Wait()
		if ran.Load() {
			t.Error("unexpected job invocation")
		}
	})
}

// Start cron, add a job, remove it, expect it doesn't run.
func TestRemoveWhileRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var ran atomic.Bool

		cron := newWithSeconds()
		cron.Start()
		defer cron.Stop()
		id, _ := cron.AddFunc("* * * * * ?", func() { ran.Store(true) })
		cron.Remove(id)

		time.Sleep(time.Second)
		synctest.Wait()
		if ran.Load() {
			t.Error("unexpected job invocation")
		}
	})
}

// Test timing with Entries.
func TestSnapshotEntries(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := New()
	cron.AddFunc("@every 2s", func() { wg.Done() })
	cron.Start()
	defer cron.Stop()

	// Cron should fire in 2 seconds. After 1 second, call Entries.
	time.Sleep(jobTimeout)
	cron.Entries()

	// Even though Entries was called, the cron should fire at the 2 second mark.
	select {
	case <-time.After(jobTimeout):
		t.Error("expected job runs at 2 second mark")
	case <-wait(wg):
	}
}

// Only the two due entries should run on the same tick, alongside future
// entries and jobs removed before and after startup.
func TestMultipleEntries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newWithSeconds()
		var first, second, unexpected atomic.Int32
		add := func(spec string, calls *atomic.Int32) EntryID {
			id, err := c.AddFunc(spec, func() { calls.Add(1) })
			if err != nil {
				t.Fatal(err)
			}
			return id
		}
		add("0 0 0 1 1 ?", &unexpected)
		add("* * * * * ?", &first)
		before := add("* * * * * ?", &unexpected)
		after := add("* * * * * ?", &unexpected)
		add("0 0 0 31 12 ?", &unexpected)
		add("* * * * * ?", &second)

		c.Remove(before)
		c.Start()
		defer c.Stop()
		c.Remove(after)
		time.Sleep(time.Second)
		synctest.Wait()
		if first.Load() != 1 || second.Load() != 1 || unexpected.Load() != 0 {
			t.Errorf("job counts: first %d, second %d, unexpected %d", first.Load(), second.Load(), unexpected.Load())
		}
	})
}

// Test running the same job twice.
func TestRunningJobTwice(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(2)

	cron := newWithSeconds()
	cron.AddFunc("0 0 0 1 1 ?", func() {})
	cron.AddFunc("0 0 0 31 12 ?", func() {})
	cron.AddFunc("* * * * * ?", func() { wg.Done() })

	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(2 * jobTimeout):
		t.Error("expected job fires 2 times")
	case <-wait(wg):
	}
}

func TestRunningMultipleSchedules(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(2)

	cron := newWithSeconds()
	cron.AddFunc("0 0 0 1 1 ?", func() {})
	cron.AddFunc("0 0 0 31 12 ?", func() {})
	cron.AddFunc("* * * * * ?", func() { wg.Done() })
	cron.Schedule(Every(time.Minute), FuncJob(func() {}))
	cron.Schedule(Every(time.Second), FuncJob(func() { wg.Done() }))
	cron.Schedule(Every(time.Hour), FuncJob(func() {}))

	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(2 * jobTimeout):
		t.Error("expected job fires 2 times")
	case <-wait(wg):
	}
}

// Test that the cron is run in the local time zone (as opposed to UTC).
func TestLocalTimezone(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(2)

	now := time.Now()
	// FIX: Issue #205
	// This calculation doesn't work in seconds 58 or 59.
	// Take the easy way out and sleep.
	if now.Second() >= 58 {
		time.Sleep(2 * time.Second)
		now = time.Now()
	}
	spec := fmt.Sprintf("%d,%d %d %d %d %d ?",
		now.Second()+1, now.Second()+2, now.Minute(), now.Hour(), now.Day(), now.Month())

	cron := newWithSeconds()
	cron.AddFunc(spec, func() { wg.Done() })
	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(jobTimeout * 2):
		t.Error("expected job fires 2 times")
	case <-wait(wg):
	}
}

// Test that the cron is run in the given time zone (as opposed to local).
func TestNonLocalTimezone(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(2)

	loc, err := time.LoadLocation("Atlantic/Cape_Verde")
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().In(loc)
	// FIX: Issue #205
	// This calculation doesn't work in seconds 58 or 59.
	// Take the easy way out and sleep.
	if now.Second() >= 58 {
		time.Sleep(2 * time.Second)
		now = time.Now().In(loc)
	}
	spec := fmt.Sprintf("%d,%d %d %d %d %d ?",
		now.Second()+1, now.Second()+2, now.Minute(), now.Hour(), now.Day(), now.Month())

	cron := New(WithLocation(loc), WithParser(secondParser))
	cron.AddFunc(spec, func() { wg.Done() })
	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(jobTimeout * 2):
		t.Error("expected job fires 2 times")
	case <-wait(wg):
	}
}

// Test that calling stop before start silently returns without
// blocking the stop channel.
func TestStopWithoutStart(t *testing.T) {
	cron := New()
	cron.Stop()
}

type testJob struct {
	wg   *sync.WaitGroup
	name string
}

func (t testJob) Run() {
	t.wg.Done()
}

// Test that adding an invalid job spec returns an error
func TestInvalidJobSpec(t *testing.T) {
	cron := New()
	_, err := cron.AddJob("this will not parse", nil)
	if err == nil {
		t.Errorf("expected an error with invalid spec, got nil")
	}
}

// Test blocking run method behaves as Start()
func TestBlockingRun(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	cron.AddFunc("* * * * * ?", func() { wg.Done() })

	var unblockChan = make(chan struct{})

	go func() {
		cron.Run()
		close(unblockChan)
	}()
	defer cron.Stop()

	select {
	case <-time.After(jobTimeout):
		t.Error("expected job fires")
	case <-unblockChan:
		t.Error("expected that Run() blocks")
	case <-wait(wg):
	}
}

// Test that double-running is a no-op
func TestStartNoop(t *testing.T) {
	t.Parallel()

	var tickChan = make(chan struct{}, 2)

	cron := newWithSeconds()
	cron.AddFunc("* * * * * ?", func() {
		tickChan <- struct{}{}
	})

	cron.Start()
	defer cron.Stop()

	// Wait for the first firing to ensure the runner is going
	<-tickChan

	cron.Start()

	<-tickChan

	// Fail if this job fires again in a short period, indicating a double-run
	select {
	case <-time.After(time.Millisecond):
	case <-tickChan:
		t.Error("expected job fires exactly twice")
	}
}

// Simple test using Runnables.
func TestJob(t *testing.T) {
	t.Parallel()

	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	cron.AddJob("0 0 0 30 Feb ?", testJob{wg, "job0"})
	cron.AddJob("0 0 0 1 1 ?", testJob{wg, "job1"})
	job2, _ := cron.AddJob("* * * * * ?", testJob{wg, "job2"})
	cron.AddJob("1 0 0 1 1 ?", testJob{wg, "job3"})
	cron.Schedule(Every(5*time.Second+5*time.Nanosecond), testJob{wg, "job4"})
	job5 := cron.Schedule(Every(5*time.Minute), testJob{wg, "job5"})

	// Test getting an Entry pre-Start.
	if actualName := cron.Entry(job2).Job.(testJob).name; actualName != "job2" {
		t.Error("wrong job retrieved:", actualName)
	}
	if actualName := cron.Entry(job5).Job.(testJob).name; actualName != "job5" {
		t.Error("wrong job retrieved:", actualName)
	}

	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(jobTimeout):
		t.FailNow()
	case <-wait(wg):
	}

	// Ensure the entries are in the right order.
	expecteds := []string{"job2", "job4", "job5", "job1", "job3", "job0"}

	var actuals []string
	for _, entry := range cron.Entries() {
		actuals = append(actuals, entry.Job.(testJob).name)
	}

	for i, expected := range expecteds {
		if actuals[i] != expected {
			t.Fatalf("Jobs not in the right order.  (expected) %s != %s (actual)", expecteds, actuals)
		}
	}

	// Test getting Entries.
	if actualName := cron.Entry(job2).Job.(testJob).name; actualName != "job2" {
		t.Error("wrong job retrieved:", actualName)
	}
	if actualName := cron.Entry(job5).Job.(testJob).name; actualName != "job5" {
		t.Error("wrong job retrieved:", actualName)
	}
}

// Issue #206
// Ensure that the next run of a job after removing an entry is accurate.
func TestScheduleAfterRemoval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cron := newWithSeconds()
		hourJob := cron.Schedule(Every(time.Hour), FuncJob(func() {}))
		var calls atomic.Int32
		cron.Schedule(Every(time.Second), FuncJob(func() {
			if calls.Add(1) == 2 {
				// Remove the other job at 2.75s. The next tick is still due at 3s.
				time.Sleep(750 * time.Millisecond)
				cron.Remove(hourJob)
			}
		}))

		cron.Start()
		defer cron.Stop()
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if got := calls.Load(); got != 3 {
			t.Errorf("job ran %d times in three seconds, want 3", got)
		}
	})
}

type slowSchedule struct{}

func (slowSchedule) Next(t time.Time) time.Time {
	time.Sleep(4 * time.Second)
	return t.Add(5 * time.Second)
}

func TestJobRunsAtCalculatedDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		ran := make(chan time.Time, 1)
		c.Schedule(slowSchedule{}, FuncJob(func() { ran <- time.Now() }))
		start := time.Now()
		c.Start()
		defer c.Stop()

		for _, want := range []time.Duration{5 * time.Second, 10 * time.Second} {
			if elapsed := (<-ran).Sub(start); elapsed != want {
				t.Errorf("job ran after %v, want %v", elapsed, want)
			}
		}
	})
}

type ZeroSchedule struct{}

func (*ZeroSchedule) Next(time.Time) time.Time {
	return time.Time{}
}

func TestJobWithZeroTimeDoesNotRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cron := newWithSeconds()
		var calls atomic.Int64
		cron.AddFunc("* * * * * *", func() { calls.Add(1) })
		var ran atomic.Bool
		job := FuncJob(func() { ran.Store(true) })
		cron.Schedule(new(ZeroSchedule), job)
		id, err := cron.AddJobWithJitter("0 0 0 31 2 *", job, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		cron.Start()
		defer cron.Stop()
		if next := cron.Entry(id).Next; !next.IsZero() {
			t.Fatalf("February 31 with jitter has next run %v, want zero", next)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if ran.Load() {
			t.Error("job with no next run was invoked")
		}
		if got := calls.Load(); got != 1 {
			t.Errorf("regular job ran %d times, want 1", got)
		}
	})
}

func TestStopWaitsOnlyForItsRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		firstJob := make(chan struct{})
		id := c.Schedule(Every(time.Second), FuncJob(func() { <-firstJob }))
		c.Start()
		time.Sleep(time.Second)
		synctest.Wait()
		firstStop := c.Stop()
		repeatedStop := c.Stop()
		synctest.Wait()
		if firstStop.Err() != nil || repeatedStop.Err() != nil {
			t.Error("stopping the first run completed before its job finished")
		}
		c.Remove(id)

		secondJob := make(chan struct{})
		c.Schedule(Every(time.Second), FuncJob(func() { <-secondJob }))
		go c.Run()
		time.Sleep(time.Second)
		synctest.Wait()
		secondStop := c.Stop()

		close(firstJob)
		synctest.Wait()
		if firstStop.Err() == nil || repeatedStop.Err() == nil {
			t.Error("stopping the first run still waits for the second job")
		}
		if secondStop.Err() != nil {
			t.Error("stopping the second run completed before its job finished")
		}
		close(secondJob)
		<-secondStop.Done()
	})
}

func TestStopAndWait(t *testing.T) {
	run := func(name string, test func(*testing.T)) {
		t.Run(name, func(t *testing.T) { synctest.Test(t, test) })
	}
	run("nothing running, returns immediately", func(t *testing.T) {
		cron := newWithSeconds()
		cron.Start()
		ctx := cron.Stop()
		select {
		case <-ctx.Done():
		case <-time.After(time.Millisecond):
			t.Error("context was not done immediately")
		}
	})

	run("repeated calls to Stop", func(t *testing.T) {
		cron := newWithSeconds()
		cron.Start()
		_ = cron.Stop()
		time.Sleep(time.Millisecond)
		ctx := cron.Stop()
		select {
		case <-ctx.Done():
		case <-time.After(time.Millisecond):
			t.Error("context was not done immediately")
		}
	})

	run("a couple fast jobs added, still returns immediately", func(t *testing.T) {
		cron := newWithSeconds()
		cron.AddFunc("* * * * * *", func() {})
		cron.Start()
		cron.AddFunc("* * * * * *", func() {})
		cron.AddFunc("* * * * * *", func() {})
		cron.AddFunc("* * * * * *", func() {})
		time.Sleep(time.Second)
		synctest.Wait()
		ctx := cron.Stop()
		select {
		case <-ctx.Done():
		case <-time.After(time.Millisecond):
			t.Error("context was not done immediately")
		}
	})

	run("a couple fast jobs and a slow job added, waits for slow job", func(t *testing.T) {
		cron := newWithSeconds()
		cron.AddFunc("* * * * * *", func() {})
		cron.Start()
		cron.AddFunc("* * * * * *", func() { time.Sleep(2 * time.Second) })
		cron.AddFunc("* * * * * *", func() {})
		time.Sleep(time.Second)
		synctest.Wait()

		ctx := cron.Stop()

		// Verify that it is not done for at least 750ms
		select {
		case <-ctx.Done():
			t.Error("context was done too quickly immediately")
		case <-time.After(750 * time.Millisecond):
			// expected, because the job sleeping for 1 second is still running
		}

		// Verify that it IS done in the next 500ms (giving 250ms buffer)
		select {
		case <-ctx.Done():
			// expected
		case <-time.After(1500 * time.Millisecond):
			t.Error("context not done after job should have completed")
		}
	})

	run("repeated calls to stop, waiting for completion and after", func(t *testing.T) {
		cron := newWithSeconds()
		cron.AddFunc("* * * * * *", func() {})
		cron.AddFunc("* * * * * *", func() { time.Sleep(2 * time.Second) })
		cron.Start()
		cron.AddFunc("* * * * * *", func() {})
		time.Sleep(time.Second)
		synctest.Wait()
		ctx := cron.Stop()
		ctx2 := cron.Stop()

		// Verify that it is not done for at least 1500ms
		select {
		case <-ctx.Done():
			t.Error("context was done too quickly immediately")
		case <-ctx2.Done():
			t.Error("context2 was done too quickly immediately")
		case <-time.After(1500 * time.Millisecond):
			// expected, because the job sleeping for 2 seconds is still running
		}

		// Verify that it IS done in the next 1s (giving 500ms buffer)
		select {
		case <-ctx.Done():
			// expected
		case <-time.After(time.Second):
			t.Error("context not done after job should have completed")
		}

		// Verify that ctx2 is also done.
		select {
		case <-ctx2.Done():
			// expected
		case <-time.After(time.Millisecond):
			t.Error("context2 not done even though context1 is")
		}

		// Verify that a new context retrieved from stop is immediately done.
		ctx3 := cron.Stop()
		select {
		case <-ctx3.Done():
			// expected
		case <-time.After(time.Millisecond):
			t.Error("context not done even when cron Stop is completed")
		}
	})
}

func TestMultiThreadedStartAndStop(t *testing.T) {
	cron := New()
	go cron.Run()
	time.Sleep(2 * time.Millisecond)
	cron.Stop()
}

func wait(wg *sync.WaitGroup) chan bool {
	ch := make(chan bool)
	go func() {
		wg.Wait()
		ch <- true
	}()
	return ch
}

func stop(cron *Cron) chan bool {
	ch := make(chan bool)
	go func() {
		cron.Stop()
		ch <- true
	}()
	return ch
}

// newWithSeconds returns a Cron with the seconds field enabled.
func newWithSeconds() *Cron {
	return New(WithParser(secondParser), WithChain())
}
