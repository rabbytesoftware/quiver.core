package platform_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/platform"
	"github.com/rabbytesoftware/quiver.core/tests/contractexample"
)

func TestDTO_Data_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/platform.json", platform.DTO{Platform: "linux/amd64"})
}
