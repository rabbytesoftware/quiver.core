package dto_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

func TestAcceptedTypeDTO_List_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/accepted_types.json", crowbarAccepts())
}

func crowbarAccepts() []dto.AcceptedTypeDTO {
	return []dto.AcceptedTypeDTO{
		{Key: "extension", Label: "Extension", Plural: "Extensions"},
		{Key: "theme", Label: "Theme", Plural: "Themes"},
	}
}
