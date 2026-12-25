package parentturn_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestEnter_UpdatesThatDropTheSameGoOneAfterTheOther(
	t *testing.T,
) {
	const library, gadget = domain.Namespace("github.com/acme/library@stable"), domain.Namespace("github.com/acme/gadget@stable")
	first, second, other := domain.Namespace("github.com/acme/first@stable"), domain.Namespace("github.com/acme/second@stable"), domain.Namespace("github.com/acme/other@stable")
	drops := map[domain.Namespace][]domain.Namespace{first: {library}, second: {gadget, library}, other: {gadget}}
	turns, freed := turnsOf(), 0
	turns.OnFree(func() { freed++ })
	turns.DroppedBy(func(
		_ context.Context,
		job downloadjob.Job,
	) ([]domain.Namespace, error) {
		return drops[job.Namespace], nil
	})
	entering := func(ns domain.Namespace) (func(), bool) {
		done, entered, err := turns.Enter(t.Context(), jobOf(ns, downloadjob.VerbUpdate))
		require.NoError(t, err)
		isFree, err := turns.IsFree(t.Context(), jobOf(ns, downloadjob.VerbUpdate))
		require.NoError(t, err)
		assert.Equal(t, entered, isFree)
		return done, entered
	}

	doneFirst, entered := entering(first)
	require.True(t, entered)
	_, entered = entering(second)
	require.False(t, entered)
	doneOther, entered := entering(other)
	require.True(t, entered)
	doneFirst()
	_, entered = entering(second)
	require.False(t, entered)
	doneOther()
	require.Equal(t, 2, freed)
	_, entered = entering(second)

	assert.True(t, entered)
}

func TestEnter_WhatAnUpdateDropsCannotBeRead(
	t *testing.T,
) {
	turns := turnsOf()
	turns.DroppedBy(func(
		context.Context,
		downloadjob.Job,
	) ([]domain.Namespace, error) {
		return nil, assert.AnError
	})

	_, _, err := turns.Enter(t.Context(), jobOf(server, downloadjob.VerbUpdate))
	require.ErrorIs(t, err, assert.AnError)
	_, err = turns.IsFree(t.Context(), jobOf(server, downloadjob.VerbUpdate))

	require.ErrorIs(t, err, assert.AnError)
}

func TestEnter_ASwitchAndAnUpdateThatDropTheSameGoOneAfterTheOther(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library@stable")
	updating, switching := jobOf("github.com/acme/first@stable", downloadjob.VerbUpdate), jobOf("github.com/acme/second@stable", downloadjob.VerbSwitch)
	for name, order := range map[string][]downloadjob.Job{
		"the update first": {updating, switching},
		"the switch first": {switching, updating},
	} {
		t.Run(name, func(t *testing.T) {
			turns := turnsOf()
			turns.DroppedBy(func(
				context.Context,
				downloadjob.Job,
			) ([]domain.Namespace, error) {
				return []domain.Namespace{library}, nil
			})

			leave, entered, err := turns.Enter(t.Context(), order[0])
			require.NoError(t, err)
			_, isBeside, err := turns.Enter(t.Context(), order[1])
			require.NoError(t, err)
			leave()
			_, isNext, err := turns.Enter(t.Context(), order[1])
			require.NoError(t, err)

			assert.Equal(t, []bool{true, false, true}, []bool{entered, isBeside, isNext})
		})
	}
}
