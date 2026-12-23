package dto_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

func gameMethods() []dto.MethodDTO {
	return []dto.MethodDTO{
		{Name: "install", Kind: "lifecycle", Consent: dto.ConsentDTO{Required: false, Permissions: []dto.ConsentPermissionDTO{}}},
		{Name: "execute", Kind: "lifecycle", Consent: dto.ConsentDTO{Required: true, Permissions: []dto.ConsentPermissionDTO{
			{Type: "internet", Arrow: "github.com/acme/game@stable", Ports: []string{"GAME_PORT"}},
		}}},
		{Name: "backup", Kind: "custom", AvailableIn: []string{"running"}, Consent: dto.ConsentDTO{Required: false, Permissions: []dto.ConsentPermissionDTO{}}},
	}
}

func TestMethodDTO_List_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/arrow_methods.json", gameMethods())
}
