package extension_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestAcceptedTypeDTO_List_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/accepted_types.json", []extension.AcceptedTypeDTO{
		{Key: "extension", Label: "Extension", Plural: "Extensions"},
		{Key: "theme", Label: "Theme", Plural: "Themes"},
	})
}

func TestAcceptedTypeDTOsFrom(
	t *testing.T,
) {
	got := extension.AcceptedTypeDTOsFrom([]domain.ExtensionType{
		{Key: "theme", Label: "Theme", Plural: "Themes", Rules: map[string]domain.StepRule{"install": {}}},
		{Key: "extension", Label: "Extension", Plural: "Extensions"},
	})

	assert.Equal(t, []extension.AcceptedTypeDTO{
		{Key: "theme", Label: "Theme", Plural: "Themes"},
		{Key: "extension", Label: "Extension", Plural: "Extensions"},
	}, got)
	assert.Nil(t, extension.AcceptedTypeDTOsFrom(nil))
}
