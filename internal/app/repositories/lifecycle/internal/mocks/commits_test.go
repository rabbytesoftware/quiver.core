package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestCommits_Wait_ReturnsWhenAllAreDone(
	t *testing.T,
) {
	const row = domain.Namespace("github.com/u/r@stable")
	commits := mocks.NewCommits()

	assert.True(t, commits.Begin(row))
	assert.True(t, commits.InFlight(row))
	go commits.Done(row)
	commits.Wait()

	assert.False(t, commits.InFlight(row))
}

func TestCommits_Begin_RefusedByAShutdown_IsNotWaitedFor(
	t *testing.T,
) {
	commits := mocks.NewCommits()
	assert.NoError(t, commits.Drain(t.Context()))

	assert.False(t, commits.Begin("github.com/u/r@stable"))
	commits.Wait()
}
