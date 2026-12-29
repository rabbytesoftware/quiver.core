package starting_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client/internal/starting"
)

func TestRead_OnlyACoreThatIsStarting(
	t *testing.T,
) {
	err := starting.Read(http.StatusServiceUnavailable, `{"status":"starting","reason":"wait"}`)
	require.EqualError(t, err, "Core is starting: wait")
	assert.True(t, starting.Is(err))

	assert.NoError(t, starting.Read(http.StatusServiceUnavailable, `{"status":"full"}`))
	assert.NoError(t, starting.Read(http.StatusServiceUnavailable, "busy"))
	assert.NoError(t, starting.Read(http.StatusInternalServerError, `{"status":"starting"}`))
	assert.False(t, starting.Is(errors.New("another")))
}
