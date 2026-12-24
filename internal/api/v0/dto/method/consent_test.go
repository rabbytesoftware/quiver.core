package method_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/method"
)

func TestConsentDTO_ArrowWithService_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/consent_with_service.json", method.ConsentDTO{Required: true, Permissions: []method.ConsentPermissionDTO{
		{Type: "internet", Arrow: "github.com/acme/shop@stable", Ports: []string{"SHOP_PORT"}},
		{Type: "internet", Arrow: "github.com/acme/database@stable", Ports: []string{"DATABASE_PORT"}},
	}})
}
