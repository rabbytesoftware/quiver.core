package dto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type extensionFields struct {
	extends       string
	extensionType string
	accepts       []extension.AcceptedTypeDTO
}

func TestExtensionFields_AreTheSameInEveryBody(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		arrow domain.Arrow
		want  extensionFields
	}{
		{name: "a whole arrow"},
		{
			name:  "an extension",
			arrow: domain.Arrow{Extends: &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}},
			want:  extensionFields{extends: "github.com/char2cs/crowbar", extensionType: "theme"},
		},
		{
			name:  "a parent",
			arrow: domain.Arrow{Extensions: []domain.ExtensionType{{Key: "theme", Label: "Theme", Plural: "Themes"}, {Key: "extension"}}},
			want:  extensionFields{accepts: []extension.AcceptedTypeDTO{{Key: "theme", Label: "Theme", Plural: "Themes"}, {Key: "extension"}}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			facts := models.ExtensionOf(tc.arrow)
			item := dto.ArrowListItemDTOFrom(models.ArrowListDTO{Extension: facts})
			detail := dto.ArrowDetailDTOFrom(&models.ArrowDetailDTO{Extension: facts})
			found := dto.SearchResultDTOFrom(models.SearchResult{Extension: facts})
			streamed := dto.SearchResultDTOFromDiscovery(discovery.Result{Arrow: tc.arrow})
			member := dto.CollectionDetailDTOFrom(&models.CollectionDetailDTO{Arrows: []models.CollectionArrowDTO{{Extension: facts}}}).Arrows[0]
			shelf := models.HomeShelf{Arrows: []models.SearchResult{{Extension: facts}}}
			home := dto.HomeDTOFrom(models.Home{Shelves: []models.HomeShelf{shelf}}).Shelves[0].Arrows[0]

			assert.Equal(t, tc.want, extensionFields{item.Extends, item.ExtensionType, item.Accepts})
			assert.Equal(t, tc.want, extensionFields{detail.Extends, detail.ExtensionType, detail.Accepts})
			assert.Equal(t, tc.want, extensionFields{found.Extends, found.ExtensionType, found.Accepts})
			assert.Equal(t, tc.want, extensionFields{streamed.Extends, streamed.ExtensionType, streamed.Accepts})
			assert.Equal(t, tc.want, extensionFields{member.Extends, member.ExtensionType, member.Accepts})
			assert.Equal(t, tc.want, extensionFields{home.Extends, home.ExtensionType, home.Accepts})
		})
	}
}
