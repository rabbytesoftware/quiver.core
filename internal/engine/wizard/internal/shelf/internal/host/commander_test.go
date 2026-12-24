package host_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/host"
)

func TestExecCommander_Run_ReturnsOutput(
	t *testing.T,
) {
	program, err := os.Executable()
	require.NoError(t, err)

	out, err := host.NewCommander().Run(t.Context(), program, "-test.list=^"+t.Name()+"$")

	require.NoError(t, err)
	assert.Contains(t, string(out), t.Name())
}

func TestExecCommander_Run_MissingBinary(t *testing.T) {
	_, err := host.NewCommander().Run(context.Background(), "quiver-shelf-no-such-binary")

	assert.Error(t, err)
}
