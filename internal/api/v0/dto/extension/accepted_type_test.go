package extension_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
)

func TestAcceptedTypeDTO_List_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/accepted_types.json", []extension.AcceptedTypeDTO{
		{Key: "extension", Label: "Extension", Plural: "Extensions"},
		{Key: "theme", Label: "Theme", Plural: "Themes"},
	})
}
