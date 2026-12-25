package arrowinternal_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	arrowinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type naming struct {
	name  string
	topic string
	write error
	want  []string
}

func TestProjectNaming_WhatAnArrowNamesIsKeptOnceItsRowIsWritten(
	t *testing.T,
) {
	testCases := []naming{
		{"an arrow that is added", "arrow.added.", nil, []string{"row", "names"}},
		{"an arrow that advances", "arrow.advanced.", nil, []string{"row", "names"}},
		{"a manifest that is staged", "arrow.manifest_refreshed.", nil, []string{"row", "names"}},
		{"a row that can't be written", "arrow.added.", assert.AnError, []string{"row"}},
		{"an arrow that is installed", "arrow.installed.", nil, []string{"row", "names"}},
		{"another change", "arrow.last_used.", nil, []string{"row"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { assert.Equal(t, tc.want, happenedOn(t, tc)) })
	}
}

func happenedOn(
	t *testing.T,
	tc naming,
) (order []string) {
	t.Helper()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { assert.NoError(t, axArrow.Shutdown(context.Background())) })
	happened := make(chan string, 2)
	store := &arrowStoreMocks.MockCQRS{ProjectFn: func(
		context.Context,
		domain.Arrow,
	) error {
		happened <- "row"
		return tc.write
	}}
	keep := func(
		context.Context,
		domain.Arrow,
	) error {
		happened <- "names"
		return nil
	}
	_, err := arrowinternal.RegisterReactions(axArrow, store, nil, nil, keep)
	require.NoError(t, err)

	_, err = axArrow.SendWait(t.Context(), emitArrowCmd{ns: testNs(), eventName: tc.topic + testNs().String()})
	require.NoError(t, err)
	axArrow.WaitPublish()
	close(happened)
	for one := range happened {
		order = append(order, one)
	}
	return order
}

func TestProjectNaming_WhatCannotBeKeptIsTriedAgain(
	t *testing.T,
) {
	events, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	snapshots, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	answers, failed, kept := []error{assert.AnError}, make(chan error, 1), make(chan domain.Namespace, 1)
	onFailure := func(
		_ context.Context,
		_ asynxModels.Event[domain.Arrow],
		failure error,
		_ int,
	) {
		failed <- failure
	}
	axArrow, err := bind.Build(asynx.New[domain.Arrow]().
		WithDeliveryErrorHandler(onFailure).WithEventStore(events).WithSnapshotStore(snapshots), events, snapshots)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, axArrow.Shutdown(context.Background())) })
	keep := func(
		_ context.Context,
		arrow domain.Arrow,
	) error {
		if len(answers) == 0 {
			kept <- arrow.Namespace
			return nil
		}
		answer := answers[0]
		answers = answers[1:]
		return answer
	}
	_, err = arrowinternal.RegisterReactions(axArrow, &arrowStoreMocks.MockCQRS{}, nil, nil, keep)
	require.NoError(t, err)
	axArrow.Ready()

	_, err = axArrow.Send(t.Context(), arrowcmds.AddArrow{Namespace: testNs()})

	require.NoError(t, err)
	require.ErrorIs(t, <-failed, assert.AnError)
	assert.Equal(t, testNs(), <-kept)
}
