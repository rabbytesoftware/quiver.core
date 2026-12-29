package discovery

import (
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

// stream serialises the caller's callback, so an emit written for one goroutine
// stays correct while the fetch pool runs many.
type stream struct {
	mu      sync.Mutex
	emit    func(Result)
	accepts func(domain.Arrow) bool
}

func newStream(
	emit func(Result),
	accepts func(domain.Arrow) bool,
) *stream {
	return &stream{emit: emit, accepts: accepts}
}

func everyArrow(
	domain.Arrow,
) bool {
	return true
}

func (s *stream) send(
	result Result,
) {
	if s.emit == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit(result)
}
