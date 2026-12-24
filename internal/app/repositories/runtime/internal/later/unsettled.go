package later

import (
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Unsettled struct {
	mu     sync.Mutex
	causes map[domain.Namespace]error
	taken  map[domain.Namespace]bool
}

func (u *Unsettled) Add(
	ns domain.Namespace,
	cause error,
) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.causes == nil {
		u.causes = map[domain.Namespace]error{}
	}
	u.causes[ns] = cause
}

func (u *Unsettled) Take(
	ns domain.Namespace,
) (isTaken bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.causes[ns] == nil || u.taken[ns] {
		return false
	}
	if u.taken == nil {
		u.taken = map[domain.Namespace]bool{}
	}
	u.taken[ns] = true
	delete(u.causes, ns)
	return true
}

func (u *Unsettled) Return(
	ns domain.Namespace,
) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.taken, ns)
}

func (u *Unsettled) All() []domain.Namespace {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Sorted(maps.Keys(u.causes))
}

func (u *Unsettled) Of(
	ns domain.Namespace,
) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.taken[ns] {
		return fmt.Errorf("%s: %w", ns, ErrTaken)
	}
	return u.causes[ns]
}
