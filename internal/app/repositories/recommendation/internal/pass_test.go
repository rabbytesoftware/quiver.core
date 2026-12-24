package recommendationinternal

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPass_Outcome(
	t *testing.T,
) {
	over, cancel := context.WithCancel(context.Background())
	cancel()
	hosts := map[string]time.Duration{"github.com": time.Minute, "gitlab.com": time.Hour}

	require.NoError(t, (&pass{}).outcome(context.Background()))
	require.ErrorIs(t, (&pass{}).outcome(over), context.Canceled)

	var busy *HostsBusyError
	require.ErrorAs(t, (&pass{busy: hosts}).outcome(context.Background()), &busy)
	assert.Equal(t, time.Hour, busy.RetryAfter)
}

func TestPass_Take_NobodyIsAskedOnceItIsOver(
	t *testing.T,
) {
	over, cancel := context.WithCancel(context.Background())
	cancel()
	p := &pass{}

	p.take(over, Shelf{ID: "popular"})

	assert.Equal(t, &pass{}, p)
}
