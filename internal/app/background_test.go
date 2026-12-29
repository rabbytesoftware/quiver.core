package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestContainer_StopsTheVersionChecksAndTheRenewalOfPorts(
	t *testing.T,
) {
	var stopped []string
	c := &Container{repos: &repositories.Container{
		Arrow: &ucmocks.MockArrow{StopWatchingVersionsFn: func() { stopped = append(stopped, "version checks") }},
		Runtime: &ucmocks.MockRuntime{
			StopRenewalFn: func(
				context.Context,
			) error {
				stopped = append(stopped, "renewal of ports")
				return assert.AnError
			},
		},
	}}

	c.stopWatchingVersions()
	require.ErrorIs(t, c.stopRenewal(t.Context()), assert.AnError)

	assert.Equal(t, []string{"version checks", "renewal of ports"}, stopped)
}
