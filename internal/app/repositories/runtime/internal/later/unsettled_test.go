package later_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func nothing(
	context.Context,
) {
}

func TestUnsettled_IsDoneAgainOnce(
	t *testing.T,
) {
	u, times := later.Unsettled{}, 0
	require.NoError(t, u.Settle(t.Context(), "a/app@v1"))
	u.Add("b/app@v1", assert.AnError, nothing)
	u.Add("a/app@v1", assert.AnError, func(context.Context) { times++ })
	assert.Equal(t, []domain.Namespace{"a/app@v1", "b/app@v1"}, u.All())

	require.NoError(t, u.Settle(t.Context(), "a/app@v1"))
	require.NoError(t, u.Settle(t.Context(), "a/app@v1"))

	assert.Equal(t, 1, times)
	assert.Equal(t, []domain.Namespace{"b/app@v1"}, u.All())
}

func TestUnsettled_WhatFailsAgain_IsKept(
	t *testing.T,
) {
	u := later.Unsettled{}
	u.Add("a/app@v1", assert.AnError, func(context.Context) { u.Add("a/app@v1", assert.AnError, nothing) })

	require.ErrorIs(t, u.Settle(t.Context(), "a/app@v1"), assert.AnError)
	assert.Equal(t, []domain.Namespace{"a/app@v1"}, u.All())
	require.NoError(t, u.Settle(t.Context(), "a/app@v1"))
	assert.Empty(t, u.All())
}

func TestUnsettled_AnotherWaitsUntilItIsSettled(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		u, goOn, order := later.Unsettled{}, make(chan struct{}), make(chan string, 2)
		u.Add("a/app@v1", assert.AnError, func(context.Context) {
			<-goOn
			order <- "settled"
		})
		go func() { assert.NoError(t, u.Settle(t.Context(), "a/app@v1")) }()
		synctest.Wait()
		assert.Equal(t, []domain.Namespace{"a/app@v1"}, u.All(), "it can still fail again")
		go func() {
			assert.NoError(t, u.Settle(t.Context(), "a/app@v1"))
			order <- "went on"
		}()
		gaveUp, giveUp := context.WithCancel(t.Context())
		giveUp()
		synctest.Wait()
		require.ErrorIs(t, u.Settle(gaveUp, "a/app@v1"), context.Canceled)

		close(goOn)
		synctest.Wait()

		assert.Equal(t, []string{"settled", "went on"}, []string{<-order, <-order})
	})
}

func TestUnsettled_IsDoneEvenIfTheOrderIsGivenUp(
	t *testing.T,
) {
	u, given := later.Unsettled{}, assert.AnError
	ctx, cancel := context.WithCancel(t.Context())
	u.Add("a/app@v1", assert.AnError, func(ctx context.Context) {
		cancel()
		given = ctx.Err()
	})

	require.NoError(t, u.Settle(ctx, "a/app@v1"))

	assert.NoError(t, given)
}

func TestUnsettled_WhatIsDropped_IsNeverDone(
	t *testing.T,
) {
	u := later.Unsettled{}
	u.Drop("a/app@v1")
	u.Add("a/app@v1", assert.AnError, func(context.Context) { t.Error("done although it was dropped") })

	u.Drop("a/app@v1")

	require.NoError(t, u.Settle(t.Context(), "a/app@v1"))
	assert.Empty(t, u.All())
}

func TestUnsettled_SaysOnceThatARowWasSettled(
	t *testing.T,
) {
	u := later.Unsettled{}
	assert.False(t, u.TakeSettled())
	u.Add("a/app@v1", assert.AnError, func(context.Context) { u.Add("a/app@v1", assert.AnError, nothing) })

	require.Error(t, u.Settle(t.Context(), "a/app@v1"))
	assert.False(t, u.TakeSettled(), "it failed again")
	require.NoError(t, u.Settle(t.Context(), "a/app@v1"))
	assert.True(t, u.TakeSettled())
	assert.False(t, u.TakeSettled())
	require.NoError(t, u.Settle(t.Context(), "a/app@v1"))
	assert.False(t, u.TakeSettled(), "there was nothing to settle")
}

func TestUnsettled_AWriteCountsAlthoughMoreIsLeftToDo(
	t *testing.T,
) {
	u := later.Unsettled{}
	u.Add("a/app@v1", assert.AnError, func(ctx context.Context) {
		later.NoteWrite(ctx)
		u.Add("a/app@v1", assert.AnError, nothing)
	})

	require.Error(t, u.Settle(t.Context(), "a/app@v1"))

	assert.True(t, u.TakeSettled())
}
