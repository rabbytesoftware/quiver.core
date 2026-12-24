package runtime_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestExecution_WrittenByAnEarlierVersion(
	t *testing.T,
) {
	const written = `{"id":"41aa","method":"_execute","steps":[],"variables":{"GAME_PORT":"25565"},"pid":42,"workDir":"/arrows/game"}`
	var read domainRuntime.Execution

	require.NoError(t, json.Unmarshal([]byte(written), &read))

	assert.Equal(t, domainRuntime.Execution{
		ID: "41aa", Method: "_execute", Steps: []domainRuntime.StepProgress{}, PID: 42,
		Variables: map[string]string{"GAME_PORT": "25565"}, WorkDir: "/arrows/game",
	}, read)
	again, err := json.Marshal(read)
	require.NoError(t, err)
	assert.JSONEq(t, written, string(again))
}
