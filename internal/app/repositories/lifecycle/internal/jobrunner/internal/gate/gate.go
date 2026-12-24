package gate

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Gate struct {
	families Families

	mu   sync.Mutex
	away map[string]bool
	back map[string]bool
}

func New(
	families Families,
) *Gate {
	return &Gate{families: families, away: map[string]bool{}, back: map[string]bool{}}
}

func (g *Gate) Enter(
	ctx context.Context,
	job downloadjob.Job,
) (done func(), entered bool, err error) {
	done, entered, err = g.families.Enter(ctx, job)
	if err == nil && !entered {
		g.sendAway(job.ID)
	}
	return done, entered, err
}

func (g *Gate) sendAway(
	jobID string,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.away[jobID] = true
	delete(g.back, jobID)
}

func (g *Gate) Next(
	ctx context.Context,
	queue downloadjob.Queue,
	running string,
) (next downloadjob.Job, waits bool) {
	waiting := queue.Waiting()
	at := slices.IndexFunc(waiting, func(job downloadjob.Job) bool {
		return job.ID == running || !g.isAway(job.ID) && g.mayEnter(ctx, queue, job)
	})
	if at < 0 {
		return downloadjob.Job{}, false
	}
	return waiting[at], true
}

func (g *Gate) Returning(
	ctx context.Context,
	queue downloadjob.Queue,
) (jobIDs []string) {
	if queue.Paused {
		return nil
	}
	for _, job := range queue.Waiting() {
		if !g.isSentAway(job.ID) || !g.mayEnter(ctx, queue, job) {
			continue
		}
		jobIDs = append(jobIDs, job.ID)
	}
	return jobIDs
}

func (g *Gate) mayEnter(
	ctx context.Context,
	queue downloadjob.Queue,
	job downloadjob.Job,
) bool {
	return !queue.IsBehindAnother(job) && g.IsFree(ctx, job)
}

func (g *Gate) IsFree(
	ctx context.Context,
	job downloadjob.Job,
) bool {
	isFree, err := g.families.IsFree(ctx, job)
	if err != nil {
		slog.WarnContext(ctx, "job runner: whom a job has to wait for", "job", job.ID, "ns", job.Namespace, "err", err)
		return true
	}
	return isFree
}

func (g *Gate) isAway(
	jobID string,
) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.away[jobID] || g.back[jobID]
}

func (g *Gate) isSentAway(
	jobID string,
) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.away[jobID]
}

func (g *Gate) TakeBack(
	jobID string,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.away, jobID)
	g.back[jobID] = true
}

func (g *Gate) LineUp(
	jobID string,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.back, jobID)
}

func (g *Gate) Forget(
	isGone func(jobID string) bool,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ofGoneJob := func(jobID string, _ bool) bool { return isGone(jobID) }
	maps.DeleteFunc(g.away, ofGoneJob)
	maps.DeleteFunc(g.back, ofGoneJob)
}
