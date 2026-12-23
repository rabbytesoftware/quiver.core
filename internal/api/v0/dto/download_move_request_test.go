package dto_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

func TestDownloadMoveRequestDTO_Body_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/download_move_request.json", dto.DownloadMoveRequestDTO{Position: new(2)})
}
