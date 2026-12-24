package discovery

import (
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type stream struct {
	mu     sync.Mutex
	emit   func(Result)
	wanted func(domain.Arrow) bool
}

func newStream(
	emit func(Result),
	wanted func(domain.Arrow) bool,
) *stream {
	return &stream{emit: emit, wanted: wanted}
}

func everyArrow(
	domain.Arrow,
) bool {
	return true
}

func (s *stream) send(
	result Result,
) (sent bool) {
	if !s.wanted(result.Arrow) {
		return false
	}
	if s.emit == nil {
		return true
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit(result)
	return true
}
