package door

import (
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type EnterFn = func(
	op string,
	ns domain.Namespace,
) (leave func(), err error)

type Door interface {
	GuardNames(
		enter EnterFn,
	)
	Enter(
		op string,
		ns domain.Namespace,
	) (leave func(), err error)
}

type door struct {
	guard atomic.Pointer[EnterFn]
}

func New() Door {
	return &door{}
}

func (d *door) GuardNames(
	enter EnterFn,
) {
	d.guard.Store(&enter)
}

func (d *door) Enter(
	op string,
	ns domain.Namespace,
) (leave func(), err error) {
	enter := d.guard.Load()
	if enter == nil {
		return func() {}, nil
	}
	return (*enter)(op, ns)
}
