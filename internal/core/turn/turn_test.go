package turn_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
)

func TestTake_OneAtATimeForAKey(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		turns := turn.New[string]()
		first, err := turns.Take(t.Context(), "a")
		require.NoError(t, err)
		second := make(chan func(), 1)
		go func() {
			done, _ := turns.Take(t.Context(), "a")
			second <- done
		}()
		synctest.Wait()
		require.Empty(t, second)

		first()

		(<-second)()
		assert.Zero(t, turn.Keys(turns))
	})
}

func TestTake_OtherKeysDoNotWait(
	t *testing.T,
) {
	turns := turn.New[string]()
	first, err := turns.Take(t.Context(), "a")
	require.NoError(t, err)

	other, err := turns.Take(t.Context(), "b")

	require.NoError(t, err)
	other()
	first()
	assert.Zero(t, turn.Keys(turns))
}

func TestTake_GivesUpWithItsContext(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		turns := turn.New[string]()
		first, err := turns.Take(t.Context(), "a")
		require.NoError(t, err)
		waiting, giveUp := context.WithCancel(t.Context())
		answered := make(chan error, 1)
		go func() {
			_, err := turns.Take(waiting, "a")
			answered <- err
		}()
		synctest.Wait()

		giveUp()

		require.ErrorIs(t, <-answered, context.Canceled)
		first()
		assert.Zero(t, turn.Keys(turns))
	})
}

func TestTake_NothingForAContextThatIsOver(
	t *testing.T,
) {
	turns := turn.New[string]()
	over, cancel := context.WithCancel(t.Context())
	cancel()

	for range 64 {
		_, err := turns.Take(over, "a")
		require.ErrorIs(t, err, context.Canceled)
	}

	assert.Zero(t, turn.Keys(turns))
}
