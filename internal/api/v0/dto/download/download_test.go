package download_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/tests/contractexample"
)

func TestFrom_MatchesContract(
	t *testing.T,
) {
	testCases := map[string]domainRuntime.Download{
		"download_loading.json": {State: "loading", Received: 5_242_880, Total: new(int64(20_971_520))},
		"download_waiting.json": {State: "waiting", Place: 2},
		"download_paused.json":  {State: "paused", Place: 1, Received: 5_242_880, Total: new(int64(20_971_520))},
	}
	for example, produced := range testCases {
		t.Run(example, func(
			t *testing.T,
		) {
			contractexample.ContractExample(t, "../testdata/contract/"+example, download.From(&produced))
		})
	}
}

func TestFrom_NoDownload(
	t *testing.T,
) {
	assert.Nil(t, download.From(nil))
}
