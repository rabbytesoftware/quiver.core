package grip

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Grip interface {
	Take(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Lend(
		jobID string,
	)
	Release(
		jobID string,
	)
}

type grip struct {
	names Names

	mu   sync.Mutex
	held map[string]held
}

func New(
	names Names,
) Grip {
	return &grip{names: names, held: map[string]held{}}
}

func (g *grip) Take(
	ctx context.Context,
	job downloadjob.Job,
) error {
	names := g.of(job.ID)
	taken, err := g.taken(ctx, names.to, job.SwitchTo)
	if err != nil {
		return err
	}
	names.to = taken
	names.from, err = g.taken(ctx, names.from, job.Namespace)
	g.keep(job.ID, names)
	if err != nil {
		g.Release(job.ID)
	}
	return err
}

func (g *grip) taken(
	ctx context.Context,
	letGo func(),
	ns domain.Namespace,
) (func(), error) {
	if letGo != nil {
		return letGo, nil
	}
	return g.names.Take(ctx, ns)
}

func (g *grip) of(
	jobID string,
) held {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.held[jobID]
}

func (g *grip) keep(
	jobID string,
	names held,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held[jobID] = names
}

func (g *grip) Lend(
	jobID string,
) {
	names := g.of(jobID)
	if names.from == nil {
		return
	}
	names.from()
	names.from = nil
	g.keep(jobID, names)
}

func (g *grip) Release(
	jobID string,
) {
	g.of(jobID).release()
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.held, jobID)
}
