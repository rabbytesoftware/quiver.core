package retarget

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type grip struct {
	names Names

	mu   sync.Mutex
	held map[string]func()
}

func newGrip(
	names Names,
) *grip {
	return &grip{names: names, held: map[string]func(){}}
}

func (g *grip) take(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if g.holds(job.ID) {
		return nil
	}
	letGo, err := g.names.Take(ctx, job.Namespace, job.SwitchTo)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held[job.ID] = letGo
	return nil
}

func (g *grip) holds(
	jobID string,
) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.held[jobID] != nil
}

func (g *grip) release(
	jobID string,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	letGo := g.held[jobID]
	if letGo == nil {
		return
	}
	delete(g.held, jobID)
	letGo()
}
