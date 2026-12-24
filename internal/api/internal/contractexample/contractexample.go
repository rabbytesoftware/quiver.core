package contractexample

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
)

const RewriteVariable = "UPDATE_CONTRACT_EXAMPLES"

func ContractExample(
	t testing.TB,
	path string,
	produced any,
) {
	t.Helper()
	body := render(t, produced)
	if os.Getenv(RewriteVariable) != "" {
		require.NoError(t, fns.Write(t.Context(), path, body))
	}

	example, err := fns.Read(t.Context(), path)
	require.NoError(t, err)
	require.Equal(t, string(example), string(body))
}

func render(
	t testing.TB,
	produced any,
) []byte {
	t.Helper()
	body, err := json.MarshalIndent(produced, "", "  ")
	require.NoError(t, err)
	return append(body, '\n')
}
