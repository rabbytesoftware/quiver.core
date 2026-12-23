package method_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/method"
)

func gameMethods() []method.MethodDTO {
	return []method.MethodDTO{
		{Name: "install", Kind: "lifecycle", Consent: method.ConsentDTO{Required: false, Permissions: []method.ConsentPermissionDTO{}}},
		{Name: "execute", Kind: "lifecycle", Consent: method.ConsentDTO{Required: true, Permissions: []method.ConsentPermissionDTO{
			{Type: "internet", Arrow: "github.com/acme/game@stable", Ports: []string{"GAME_PORT"}},
		}}},
		{Name: "backup", Kind: "custom", AvailableIn: []string{"running"}, Consent: method.ConsentDTO{Required: false, Permissions: []method.ConsentPermissionDTO{}}},
	}
}

func TestMethodDTO_List_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "../testdata/contract/arrow_methods.json", gameMethods())
}
