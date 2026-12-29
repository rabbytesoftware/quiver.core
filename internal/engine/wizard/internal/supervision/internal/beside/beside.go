package beside

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

type Runs interface {
	Open(
		id string,
	)
	Run(
		ctx context.Context,
		id string,
		run func(
			ctx context.Context,
		),
	) bool
	Close(
		id string,
	)
}

type runs struct {
	mu     sync.Mutex
	groups map[string]shutdown.Group
}

func New() Runs {
	return &runs{groups: map[string]shutdown.Group{}}
}

func (r *runs) Open(
	id string,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.groups[id] = shutdown.NewGroup()
}

func (r *runs) Run(
	ctx context.Context,
	id string,
	run func(
		ctx context.Context,
	),
) bool {
	r.mu.Lock()
	group := r.groups[id]
	r.mu.Unlock()
	if group == nil {
		return false
	}
	ended := make(chan struct{})
	isAdmitted := group.Go(ctx, func(
		ctx context.Context,
	) {
		defer close(ended)
		run(ctx)
	})
	if isAdmitted {
		<-ended
	}
	return isAdmitted
}

func (r *runs) Close(
	id string,
) {
	r.mu.Lock()
	group := r.groups[id]
	delete(r.groups, id)
	r.mu.Unlock()
	if group == nil {
		return
	}
	_ = group.Stop(context.Background())
}
