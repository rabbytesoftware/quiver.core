package mocks

import (
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Commits struct {
	commits.Commits
	running sync.WaitGroup
}

func NewCommits() *Commits {
	return &Commits{Commits: commits.New()}
}

func (c *Commits) Begin(
	ns domain.Namespace,
) bool {
	if !c.Commits.Begin(ns) {
		return false
	}
	c.running.Add(1)
	return true
}

func (c *Commits) Done(
	ns domain.Namespace,
) {
	c.Commits.Done(ns)
	c.running.Done()
}

func (c *Commits) Wait() {
	c.running.Wait()
}
