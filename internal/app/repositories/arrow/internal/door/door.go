package door

import (
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Door interface {
	Passing

	GuardNames(
		guard Guard,
	)
}

type door struct {
	guard atomic.Pointer[Guard]
}

func New() Door {
	return &door{}
}

func (d *door) GuardNames(
	guard Guard,
) {
	d.guard.Store(&guard)
}

func (d *door) EnterRow(
	op string,
	ns domain.Namespace,
	arrow *domain.Arrow,
) (leave func(), err error) {
	guard := d.guard.Load()
	if guard == nil {
		return func() {}, nil
	}
	leaveName, err := (*guard).EnterName(op, ns)
	if err != nil {
		return nil, err
	}
	leaveNeeds, err := (*guard).EnterNeeds(op, arrow)
	if err != nil {
		leaveName()
		return nil, err
	}
	return func() {
		leaveNeeds()
		leaveName()
	}, nil
}

func (d *door) UseName(
	op string,
	ns domain.Namespace,
) (leave func(), err error) {
	guard := d.guard.Load()
	if guard == nil {
		return func() {}, nil
	}
	return (*guard).UseName(op, ns)
}

func (d *door) EnterNeeds(
	op string,
	arrows ...*domain.Arrow,
) (leave func(), err error) {
	guard := d.guard.Load()
	if guard == nil {
		return func() {}, nil
	}
	return (*guard).EnterNeeds(op, arrows...)
}
