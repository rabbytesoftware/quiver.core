package jobrun_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/jobrun"
)

func TestEnd_CancelsTheRunsOfItsJobAndWaitsForThem(
	t *testing.T,
) {
	runs := jobrun.New()
	first, overFirst := runs.Begin(t.Context(), "a")
	second, overSecond := runs.Begin(t.Context(), "a")
	other, overOther := runs.Begin(t.Context(), "b")
	defer overOther()
	ended := make(chan error)
	go func() { ended <- runs.End(t.Context(), "a") }()

	<-first.Done()
	overFirst()
	<-second.Done()
	overSecond()
	overSecond()

	require.NoError(t, <-ended)
	assert.NoError(t, other.Err())
}

func TestBegin_AfterItsJobWasEnded_IsCancelledAtOnce(
	t *testing.T,
) {
	runs := jobrun.New()
	require.NoError(t, runs.End(t.Context(), "a"))

	run, over := runs.Begin(t.Context(), "a")
	defer over()

	assert.ErrorIs(t, run.Err(), context.Canceled)
}

func TestBegin_WithoutAJob_IsLeftAlone(
	t *testing.T,
) {
	runs := jobrun.New()

	run, over := runs.Begin(t.Context(), "")
	over()

	assert.Equal(t, t.Context(), run)
}

func TestEnd_ARunThatGoesOn_IsWaitedForOnlySoLong(
	t *testing.T,
) {
	runs := jobrun.New()
	_, over := runs.Begin(t.Context(), "a")
	defer over()
	impatient, leave := context.WithCancel(t.Context())
	leave()

	assert.ErrorIs(t, runs.End(impatient, "a"), context.Canceled)
}
