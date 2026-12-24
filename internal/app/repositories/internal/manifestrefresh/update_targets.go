package manifestrefresh

import (
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type UpdateTargets interface {
	Set(
		of func(domain.Namespace) (domain.Available, bool),
	)
	Lookup(
		ns domain.Namespace,
	) (domain.Available, bool)
}

type updateTargets struct {
	of atomic.Pointer[func(domain.Namespace) (domain.Available, bool)]
}

func NewUpdateTargets() UpdateTargets {
	return &updateTargets{}
}

func (u *updateTargets) Set(
	of func(domain.Namespace) (domain.Available, bool),
) {
	u.of.Store(&of)
}

func (u *updateTargets) Lookup(
	ns domain.Namespace,
) (domain.Available, bool) {
	of := u.of.Load()
	if of == nil {
		return domain.Available{}, false
	}
	return (*of)(ns)
}
