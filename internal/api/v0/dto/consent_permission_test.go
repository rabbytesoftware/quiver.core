package dto_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

func TestConsentPermissionDTO_Internet_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/consent_permission.json", dto.ConsentPermissionDTO{
		Type: "internet", Arrow: "github.com/acme/game@stable", Ports: []string{"GAME_PORT"},
	})
}
