package method_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/method"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
)

func gameMethods() []method.DTO {
	return []method.DTO{
		{Name: "install", Kind: "lifecycle", Consent: method.ConsentDTO{Required: false, Permissions: []method.ConsentPermissionDTO{}}},
		{Name: "execute", Kind: "lifecycle", Consent: method.ConsentDTO{Required: true, Permissions: []method.ConsentPermissionDTO{
			{Type: "internet", Arrow: "github.com/acme/game@stable", Ports: []string{"GAME_PORT"}},
		}}},
		{Name: "backup", Kind: "custom", AvailableIn: []string{"running"}, Consent: method.ConsentDTO{Required: false, Permissions: []method.ConsentPermissionDTO{}}},
	}
}

func TestDTO_List_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/arrow_methods.json", gameMethods())
}

func TestDTOsFrom_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/arrow_methods.json", method.DTOsFrom([]domain.MethodEntry{
		{Name: domain.MethodInstall},
		{Name: domain.MethodExecute, Consent: consent.For([]consent.Permission{{
			Type: consent.PermissionTypeInternet, Arrow: "github.com/acme/game@stable", Ports: []string{"GAME_PORT"},
		}})},
		{Name: "backup", AvailableIn: []domain.ArrowState{domain.ArrowStateRunning}},
	}))
}

func TestDTOsFrom_NamesWithoutTheUnderscore(
	t *testing.T,
) {
	asked := method.ConsentDTO{Permissions: []method.ConsentPermissionDTO{}}

	assert.Equal(t, []method.DTO{
		{Name: "install", Kind: "lifecycle", Consent: asked},
		{Name: "update", Kind: "lifecycle", Consent: asked},
		{Name: "execute", Kind: "lifecycle", Consent: asked},
		{Name: "stop", Kind: "lifecycle", Consent: asked},
		{Name: "uninstall", Kind: "lifecycle", Consent: asked},
		{Name: "_seed", Kind: "custom", Consent: asked},
	}, method.DTOsFrom([]domain.MethodEntry{
		{Name: "_install"}, {Name: "_update"}, {Name: "_execute"}, {Name: "_stop"}, {Name: "_uninstall"}, {Name: "_seed"},
	}))
}

func TestDTOsFrom_NothingToRunIsAnEmptyList(
	t *testing.T,
) {
	assert.Equal(t, []method.DTO{}, method.DTOsFrom(nil))
}
