package parentturn_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
)

func TestParentTurn_IsOneForEveryVersion(
	t *testing.T,
) {
	turns := parentturn.New()
	done, err := turns.Take(t.Context(), "github.com/acme/server@stable")
	require.NoError(t, err)
	gone, leave := context.WithCancel(t.Context())
	leave()

	_, waited := turns.Take(gone, "github.com/acme/server@v1.*")
	other, otherErr := turns.Take(t.Context(), "github.com/acme/other@stable")
	done()
	again, err := turns.Take(t.Context(), "github.com/acme/server")

	require.ErrorIs(t, waited, context.Canceled)
	require.NoError(t, otherErr)
	require.NoError(t, err)
	other()
	again()
	assert.NotNil(t, again)
}
