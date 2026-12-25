package dto

import (
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type SearchResultDTO struct {
	Namespace      string                      `json:"namespace" yaml:"namespace"`
	Name           string                      `json:"name" yaml:"name"`
	Description    string                      `json:"description" yaml:"description"`
	Tags           []string                    `json:"tags" yaml:"tags"`
	Media          domain.ArrowMedia           `json:"media" yaml:"media"`
	Versions       []string                    `json:"versions" yaml:"versions"`
	CompatibleOS   []string                    `json:"compatible_os" yaml:"compatible_os"`
	Provenance     string                      `json:"provenance,omitempty" yaml:"provenance,omitempty"`
	Installed      bool                        `json:"installed" yaml:"installed"`
	Known          bool                        `json:"known" yaml:"known"`
	Stars          *int                        `json:"stars,omitempty" yaml:"stars,omitempty"`
	Source         string                      `json:"source,omitempty" yaml:"source,omitempty"`
	Origin         string                      `json:"origin,omitempty" yaml:"origin,omitempty"`
	Confidence     string                      `json:"confidence,omitempty" yaml:"confidence,omitempty"`
	HostConfidence string                      `json:"host_confidence,omitempty" yaml:"host_confidence,omitempty"`
	Extends        string                      `json:"extends,omitempty" yaml:"extends,omitempty"`
	ExtensionType  string                      `json:"extension_type,omitempty" yaml:"extension_type,omitempty"`
	Accepts        []extension.AcceptedTypeDTO `json:"accepts,omitempty" yaml:"accepts,omitempty"`
}

func SearchResultDTOFrom(
	r models.SearchResult,
) SearchResultDTO {
	return SearchResultDTO{
		Namespace:      string(r.Namespace),
		Name:           r.Name,
		Description:    r.Description,
		Tags:           nonNil(r.Tags),
		Media:          r.Media,
		Versions:       nonNil(r.Versions),
		CompatibleOS:   platformNames(r.CompatibleOS),
		Provenance:     r.Provenance,
		Installed:      r.Installed,
		Known:          r.Known,
		Stars:          r.Stars,
		Source:         r.Source,
		Origin:         r.Origin,
		Confidence:     r.Confidence,
		HostConfidence: r.HostConfidence,
		Extends:        r.Extends.String(),
		ExtensionType:  r.ExtensionType,
		Accepts:        extension.AcceptedTypeDTOsFrom(r.Accepts),
	}
}

func SearchResultDTOFromDiscovery(
	r discovery.Result,
) SearchResultDTO {
	provenance := models.ProvenanceSeen
	if r.InCatalog {
		provenance = ""
	}

	return SearchResultDTOFrom(models.SearchResult{
		Extension:      models.ExtensionOf(r.Arrow),
		Namespace:      r.Namespace,
		Name:           r.Arrow.Name,
		Description:    r.Arrow.Description,
		Tags:           r.Arrow.Tags,
		Media:          r.Arrow.Media,
		Versions:       discoveredVersions(r.Arrow.Namespace.Ref()),
		CompatibleOS:   r.Arrow.CompatibleOS(),
		Provenance:     provenance,
		Installed:      r.InCatalog,
		Known:          r.Known(),
		Stars:          models.FoundStars(r.Stars),
		Source:         r.Source,
		Origin:         r.Arrow.Origin(),
		Confidence:     r.Arrow.Confidence(),
		HostConfidence: r.Arrow.HostConfidence(domain.CurrentOS()),
	})
}

func discoveredVersions(
	ref string,
) []string {
	if ref == "" {
		return nil
	}
	return []string{ref}
}

// nonNil keeps absent lists rendering as [] rather than null, so clients can
// iterate every result the same way.
func nonNil(
	values []string,
) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func platformNames(
	oses []domain.OS,
) []string {
	names := make([]string, 0, len(oses))
	for _, os := range oses {
		names = append(names, string(os))
	}
	return names
}
