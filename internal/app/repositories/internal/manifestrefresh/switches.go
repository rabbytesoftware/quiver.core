package manifestrefresh

import (
	"context"
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type refreshSwitch = func(
	ctx context.Context,
	ns domain.Namespace,
) (version *domain.Arrow, isSwitching bool, err error)

type Switches interface {
	Set(
		refresh refreshSwitch,
	)
	Refresh(
		ctx context.Context,
		ns domain.Namespace,
	) (version *domain.Arrow, isSwitching bool, err error)
}

type switches struct {
	refresh atomic.Pointer[refreshSwitch]
}

func NewSwitches() Switches {
	return &switches{}
}

func (s *switches) Set(
	refresh refreshSwitch,
) {
	s.refresh.Store(&refresh)
}

func (s *switches) Refresh(
	ctx context.Context,
	ns domain.Namespace,
) (version *domain.Arrow, isSwitching bool, err error) {
	refresh := s.refresh.Load()
	if refresh == nil {
		return nil, false, nil
	}
	return (*refresh)(ctx, ns)
}
