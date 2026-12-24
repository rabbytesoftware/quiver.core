package method_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/method"
)

func TestConsentPermissionDTO_Internet_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/consent_permission.json", method.ConsentPermissionDTO{
		Type: "internet", Arrow: "github.com/acme/game@stable", Ports: []string{"GAME_PORT"},
	})
}
