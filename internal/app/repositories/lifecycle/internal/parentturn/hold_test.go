package parentturn

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestHold_Follow(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		by    Holder
		want  Holder
		woken bool
	}{
		{"the job of the extension", updating(maps, server), Holder{
			Arrow: maps, Doing: domain.ArrowStateUpdating, JobID: "u", Extended: server.BareNamespace(), Parent: older,
		}, true},
		{"a job of another arrow", updating(server, ""), updating(server, ""), false},
		{"the uninstall of the extension itself", leaving(maps), leaving(maps), false},
		{"the uninstall of the new parent", leaving(older), leaving(older), false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			before := make(chan struct{})
			held := &hold{by: tc.by, over: before}

			held.follow(maps, older)

			assert.Equal(t, tc.want, held.by)
			assert.Equal(t, tc.woken, held.over != before)
		})
	}
}

type lockedLinks struct {
	turns    *ParentTurn
	isLocked []bool
}

func (l *lockedLinks) Get(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return &domain.Arrow{Extends: &domain.Extends{Arrow: server.BareNamespace()}}, nil
}

func (l *lockedLinks) ParentOf(
	context.Context,
	domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	isFree := l.turns.mu.TryLock()
	if isFree {
		l.turns.mu.Unlock()
	}
	l.isLocked = append(l.isLocked, !isFree)
	return server, true, nil
}

func TestParentTurn_ReadsTheParentWhereItIsWritten(
	t *testing.T,
) {
	links := &lockedLinks{}
	links.turns = New(links, links)
	job := downloadjob.Job{ID: "u", Namespace: maps, Verb: downloadjob.VerbUpdate}

	_, err := links.turns.IsFree(t.Context(), job)
	require.NoError(t, err)
	leave, entered, err := links.turns.Enter(t.Context(), job)
	require.NoError(t, err)
	require.True(t, entered)
	leave()

	assert.Equal(t, []bool{true, true}, links.isLocked)
}
