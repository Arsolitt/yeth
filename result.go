package yeth

import "time"

// Result is the outcome of hashing one or more applications.
type Result struct {
	Hashes map[string]string // keyed by application name, 64-hex digests
	Order  []string          // topological order, or dependencies-first for HashesFor
	Stats  Stats
}

// Stats summarizes the work performed while computing a Result.
type Stats struct {
	Duration time.Duration
	Apps     int
	Files    int
	Bytes    int64
}
