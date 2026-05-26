package locking

// locking.Group is an abstraction for running functions with mutual exclusion
// over sets of keys.
type Group interface {
	// DoWithLock runs the given function with mutual exclusion over the given key.
	//
	// shared indicates whether the returned value was produced by piggy-
	// backing on another in-flight call for the same key (true) or by
	// running fn directly (false). Only SingleflightGroup can return
	// shared=true; the mutex-based implementations always return false
	// because they serialize calls rather than share results. The flag
	// is surfaced so callers can record dedup metrics distinct from
	// plain duplicates.
	DoWithLock(key string, fn func() (interface{}, error)) (v interface{}, shared bool, err error)
}
