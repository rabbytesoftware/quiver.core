package mappers

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func ArrowListDTOsFrom(
	views []models.ArrowView,
	host domain.OS,
) []models.ArrowListDTO {
	result := make([]models.ArrowListDTO, 0, len(views))
	for _, view := range views {
		result = append(result, models.ArrowListDTO{
			Extension:      models.ExtensionOf(view.Metadata),
			Namespace:      view.Namespace,
			Name:           view.Metadata.Name,
			Description:    view.Metadata.Description,
			Tags:           view.Metadata.Tags,
			Media:          view.Metadata.Media,
			Versions:       installedVersions(view.Versions, host),
			Origin:         view.Metadata.Origin(),
			Confidence:     view.Metadata.Confidence(),
			HostConfidence: view.Metadata.HostConfidence(host),
			CompatibleOS:   view.Metadata.CompatibleOS(),
			Stars:          view.Metadata.Stars,
			Startable:      view.Metadata.Startable(host),
		})
	}
	return result
}

func installedVersions(
	views []models.VersionView,
	host domain.OS,
) []models.InstalledVersionDTO {
	versions := make([]models.InstalledVersionDTO, 0, len(views))
	for _, view := range views {
		versions = append(versions, models.InstalledVersionDTO{
			Ref:         view.Namespace.Ref(),
			ResolvedRef: view.Metadata.Resolved.Ref,
			State:       view.State,
			InstalledAt: view.Metadata.InstalledAt,
			LastUsedAt:  view.Metadata.LastUsedAt,
			Startable:   view.Metadata.Startable(host),
		})
	}
	return versions
}
