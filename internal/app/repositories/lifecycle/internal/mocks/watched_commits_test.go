package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestWatchedCommits_NextDone_IsClosedOnce(
	t *testing.T,
) {
	const row = domain.Namespace("github.com/u/r@stable")
	watched := mocks.NewWatchedCommits()
	assert.True(t, watched.Begin(row))
	first, second := watched.NextDone(), watched.NextDone()

	watched.Done(row)
	later := watched.NextDone()

	assert.False(t, watched.InFlight(row))
	assert.Equal(t, []bool{true, true, false}, []bool{isClosed(first), isClosed(second), isClosed(later)})
}

func isClosed(
	done <-chan struct{},
) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}
