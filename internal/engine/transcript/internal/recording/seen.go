package recording

import "sync/atomic"

type seen struct {
	largest atomic.Int64
}

func (s *seen) size() int64 {
	return s.largest.Load()
}

func (s *seen) note(
	size int64,
) {
	before := s.largest.Load()
	for size > before && !s.largest.CompareAndSwap(before, size) {
		before = s.largest.Load()
	}
}

func (s *seen) startAt(
	size int64,
) {
	s.largest.Store(size)
}
