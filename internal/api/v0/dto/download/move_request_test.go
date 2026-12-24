package download_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

func TestMoveRequestDTO_Body_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_move_request.json", download.MoveRequestDTO{Position: new(2)})
}
