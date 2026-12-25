package switching_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/switching"
	"github.com/rabbytesoftware/quiver.core/tests/contractexample"
)

func TestRequestDTO_Body_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/switch_request.json", switching.RequestDTO{Selector: "nightly", Variables: map[string]string{}})
}
