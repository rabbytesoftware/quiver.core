package meter

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Meter interface {
	Record(
		id string,
		progress downloadjob.Progress,
	) (resized bool)
	Knows(
		id string,
	) bool
	Due(
		id string,
	) (downloadjob.Progress, bool)
	Stalled() map[string]downloadjob.Progress
	Moves() bool
	Rest(
		id string,
	)
	Forget(
		id string,
	)
	Of(
		job downloadjob.Job,
	) downloadjob.Progress
	Overlay(
		queue downloadjob.Queue,
	) downloadjob.Queue
}

type meter struct {
	interval time.Duration
	now      func() time.Time
	mu       sync.Mutex
	readings map[string]reading
}

func New(
	interval time.Duration,
	now func() time.Time,
) Meter {
	return &meter{interval: interval, now: now, readings: map[string]reading{}}
}

func (m *meter) Record(
	id string,
	progress downloadjob.Progress,
) (resized bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	before := m.readings[id]
	m.readings[id] = before.with(progress, m.now())
	return !before.sizedAs(progress)
}

func (m *meter) Knows(
	id string,
) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, known := m.readings[id]
	return known
}

func (m *meter) Due(
	id string,
) (downloadjob.Progress, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	current, known := m.readings[id]
	elapsed := now.Sub(current.since)
	if !known || !current.moves() || elapsed <= 0 || elapsed < m.interval {
		return downloadjob.Progress{}, false
	}
	current = current.sampled(now)
	m.readings[id] = current
	return current.progressWithRate(), true
}

func (m *meter) Stalled() map[string]downloadjob.Progress {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	stalled := map[string]downloadjob.Progress{}
	for id, current := range m.readings {
		if !current.stalled(now) {
			continue
		}
		m.readings[id] = current.standing()
		stalled[id] = current.progress
	}
	return stalled
}

func (m *meter) Moves() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.ContainsFunc(slices.Collect(maps.Values(m.readings)), reading.moves)
}

func (m *meter) Rest(
	id string,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, known := m.readings[id]
	if known {
		m.readings[id] = current.atRest()
	}
}

func (m *meter) Forget(
	id string,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.readings, id)
}

func (m *meter) Of(
	job downloadjob.Job,
) downloadjob.Progress {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.of(job)
}

func (m *meter) of(
	job downloadjob.Job,
) downloadjob.Progress {
	current, known := m.readings[job.ID]
	if !known {
		return downloadjob.Progress{Files: job.Files, Received: job.Received, Total: job.Total}
	}
	return current.progress
}

func (m *meter) Overlay(
	queue downloadjob.Queue,
) downloadjob.Queue {
	m.mu.Lock()
	defer m.mu.Unlock()
	jobs := make([]downloadjob.Job, len(queue.Jobs))
	for i, job := range queue.Jobs {
		jobs[i] = m.overlaid(job)
	}
	return downloadjob.Queue{Paused: queue.Paused, Jobs: jobs}
}

func (m *meter) overlaid(
	job downloadjob.Job,
) downloadjob.Job {
	if job.Stage.Finished() {
		return job
	}
	progress := m.of(job)
	job.Files, job.Received, job.Total = progress.Files, progress.Received, progress.Total
	return job
}
