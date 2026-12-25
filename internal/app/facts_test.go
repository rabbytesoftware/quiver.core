package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/adapter"
)

func TestOpenFacts_AStoreThatIsMissing_IsNamed(
	t *testing.T,
) {
	tests := map[string]func(adapters *adapter.Container){
		"asynx arrow:":       func(adapters *adapter.Container) { adapters.Arrow = adapter.Stores{} },
		"asynx runtime:":     func(adapters *adapter.Container) { adapters.Runtime = adapter.Stores{} },
		"asynx quiver:":      func(adapters *adapter.Container) { adapters.Quiver = adapter.Stores{} },
		"asynx pairingcode:": func(adapters *adapter.Container) { adapters.PairingCode = adapter.Stores{} },
		"asynx device:":      func(adapters *adapter.Container) { adapters.Device = adapter.Stores{} },
	}
	for want, takeAway := range tests {
		t.Run(want, func(t *testing.T) {
			adapters := *openAdapters(t, t.TempDir())
			takeAway(&adapters)

			opened, err := openFacts(&adapters)

			require.ErrorContains(t, err, want)
			assert.Nil(t, opened)
		})
	}
}

func TestOpenFacts_WithEveryStore_OpensThemAll(
	t *testing.T,
) {
	opened, err := openFacts(openAdapters(t, t.TempDir()))

	require.NoError(t, err)
	opened.ready()
	assert.NotNil(t, opened.arrow)
	assert.NotNil(t, opened.runtime)
	assert.NotNil(t, opened.collection)
	assert.NotNil(t, opened.pairingCode)
	assert.NotNil(t, opened.device)
}
