package locking

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestSingleflightGroup_ConcurrentDuplicatesShare confirms that
// when multiple goroutines call DoWithLock with the same key at
// roughly the same time, only one fn() invocation actually runs
// — the others piggyback on its result. shared==true is reported
// for piggybacked callers.
func TestSingleflightGroup_ConcurrentDuplicatesShare(t *testing.T) {
	sf := NewSingleflightGroup()

	const n = 10
	var fnCalls atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]int, n)
	sharedFlags := make([]bool, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			v, shared, err := sf.DoWithLock("key", func() (interface{}, error) {
				fnCalls.Add(1)
				// Hold the work long enough that the other 9 goroutines
				// arrive while we're still in flight.
				time.Sleep(50 * time.Millisecond)
				return 42, nil
			})
			if err != nil {
				t.Errorf("DoWithLock: %v", err)
				return
			}
			results[i] = v.(int)
			sharedFlags[i] = shared
		}(i)
	}
	close(start)
	wg.Wait()

	if got := fnCalls.Load(); got != 1 {
		t.Errorf("fn ran %d times, want 1 (singleflight should collapse concurrent duplicates)", got)
	}
	for i, v := range results {
		if v != 42 {
			t.Errorf("result[%d] = %d, want 42", i, v)
		}
	}
	// shared is a property of the call group, not per-caller: when
	// multiple callers piggyback, x/sync reports shared=true to ALL
	// of them, including the one that actually ran fn(). We just
	// check that every caller got the flag set.
	for i, s := range sharedFlags {
		if !s {
			t.Errorf("caller %d reported shared=false; want true (concurrent duplicates should piggyback)", i)
		}
	}
}

// TestSingleflightGroup_SequentialDuplicatesDoNotShare confirms
// that a second call for the same key arriving AFTER the first
// completes runs fn() again. This is the documented x/sync
// singleflight semantic — entries are cleared on completion.
func TestSingleflightGroup_SequentialDuplicatesDoNotShare(t *testing.T) {
	sf := NewSingleflightGroup()
	var fnCalls atomic.Int32

	for i := 0; i < 3; i++ {
		v, shared, err := sf.DoWithLock("key", func() (interface{}, error) {
			fnCalls.Add(1)
			return i, nil
		})
		if err != nil {
			t.Fatalf("DoWithLock: %v", err)
		}
		if shared {
			t.Errorf("call %d reported shared=true on sequential access; want false", i)
		}
		if v != i {
			t.Errorf("call %d v=%v, want %d", i, v, i)
		}
	}
	if got := fnCalls.Load(); got != 3 {
		t.Errorf("fn ran %d times, want 3 (sequential calls should each run fresh)", got)
	}
}

// TestSingleflightGroup_DifferentKeysIndependent confirms that
// calls for different keys don't block each other and don't
// share results.
func TestSingleflightGroup_DifferentKeysIndependent(t *testing.T) {
	sf := NewSingleflightGroup()

	v1, _, err := sf.DoWithLock("a", func() (interface{}, error) { return "alpha", nil })
	if err != nil || v1 != "alpha" {
		t.Errorf("key a: v=%v err=%v", v1, err)
	}
	v2, _, err := sf.DoWithLock("b", func() (interface{}, error) { return "beta", nil })
	if err != nil || v2 != "beta" {
		t.Errorf("key b: v=%v err=%v", v2, err)
	}
}

// TestMemLock_NeverReportsShared confirms the documented contract
// that mutex-based lockers always report shared=false — they
// serialize calls but don't share results.
func TestMemLock_NeverReportsShared(t *testing.T) {
	m := NewMemLock()
	const n = 5
	var wg sync.WaitGroup
	start := make(chan struct{})
	sharedFlags := make([]bool, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, shared, _ := m.DoWithLock("key", func() (interface{}, error) {
				time.Sleep(10 * time.Millisecond)
				return nil, nil
			})
			sharedFlags[i] = shared
		}(i)
	}
	close(start)
	wg.Wait()
	for i, s := range sharedFlags {
		if s {
			t.Errorf("MemLock call %d reported shared=true; mutex should never share", i)
		}
	}
}
