package grip

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Grip interface {
	Take(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Lend(
		job downloadjob.Job,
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
	current, isHeld := g.of(job.ID)
	if isHeld && !current.isLent {
		return nil
	}
	if isHeld {
		return g.reclaim(ctx, job, current)
	}
	letGo, err := g.names.Take(ctx, job.Names()...)
	if err != nil {
		return err
	}
	g.keep(job.ID, held{letGo: letGo})
	return nil
}

func (g *grip) reclaim(
	ctx context.Context,
	job downloadjob.Job,
	current held,
) error {
	if err := g.names.Reclaim(ctx, job.Names()...); err != nil {
		return err
	}
	g.keep(job.ID, held{letGo: current.letGo})
	return nil
}

func (g *grip) of(
	jobID string,
) (current held, isHeld bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	current, isHeld = g.held[jobID]
	return current, isHeld
}

func (g *grip) keep(
	jobID string,
	current held,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held[jobID] = current
}

func (g *grip) Lend(
	job downloadjob.Job,
) {
	current, isHeld := g.of(job.ID)
	if !isHeld {
		return
	}
	g.names.Lend(job.Namespace, job.SwitchTo)
	g.keep(job.ID, held{letGo: current.letGo, isLent: true})
}

func (g *grip) Release(
	jobID string,
) {
	current, isHeld := g.of(jobID)
	if !isHeld {
		return
	}
	current.letGo()
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.held, jobID)
}
