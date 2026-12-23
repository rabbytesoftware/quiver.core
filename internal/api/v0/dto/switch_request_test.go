package dto_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

func TestSwitchRequestDTO_Body_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/switch_request.json", dto.SwitchRequestDTO{Selector: "nightly", Variables: map[string]string{}})
}
