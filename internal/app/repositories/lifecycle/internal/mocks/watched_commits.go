package mocks

import (
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type WatchedCommits struct {
	commits.Commits
	mu      sync.Mutex
	waiting []chan struct{}
}

func NewWatchedCommits() *WatchedCommits {
	return &WatchedCommits{Commits: commits.New()}
}

func (w *WatchedCommits) NextDone() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	done := make(chan struct{})
	w.waiting = append(w.waiting, done)
	return done
}

func (w *WatchedCommits) Done(
	ns domain.Namespace,
) {
	w.Commits.Done(ns)
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, done := range w.waiting {
		close(done)
	}
	w.waiting = nil
}
