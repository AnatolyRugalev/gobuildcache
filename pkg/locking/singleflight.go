package locking

import "golang.org/x/sync/singleflight"

// SingleflightGroup deduplicates concurrent calls for the same key
// using golang.org/x/sync/singleflight. While a call for key K is in
// flight, additional callers for K wait and receive the same result
// without executing fn() themselves. Once the in-flight call
// completes, subsequent callers for K run fresh fn() invocations and
// rely on the cache check inside fn() to short-circuit cheaply.
//
// Compared to MemLock (which always serializes per-key calls under a
// mutex), SingleflightGroup wins on workloads where the same actionID
// is requested by multiple workers concurrently — the typical shape
// during a `go test`'s parallel compile phase. The N concurrent
// callers all share one fn() invocation rather than running N
// sequential ones; we observed up to 99% of PUTs being duplicate
// actionIDs in failing CI runs, all of which a real singleflight
// would collapse onto a single backend write.
//
// Sequential duplicates (a second call arriving after the first
// completed) do not share — but the local cache check inside fn()
// makes that case cheap regardless.
//
// Within-process only: like MemLock, this does not coordinate
// between multiple gobuildcache processes sharing a cache dir.
type SingleflightGroup struct {
	g singleflight.Group
}

func NewSingleflightGroup() *SingleflightGroup {
	return &SingleflightGroup{}
}

func (s *SingleflightGroup) DoWithLock(key string, fn func() (interface{}, error)) (v interface{}, shared bool, err error) {
	v, err, shared = s.g.Do(key, fn)
	return v, shared, err
}
