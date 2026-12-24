package dto

import (
	"slices"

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
	oses := make([]string, 0, len(r.CompatibleOS))
	for _, os := range r.CompatibleOS {
		oses = append(oses, string(os))
	}

	return SearchResultDTO{
		Namespace:    string(r.Namespace),
		Name:         r.Name,
		Description:  r.Description,
		Tags:         nonNil(r.Tags),
		Media:        r.Media,
		Versions:     nonNil(r.Versions),
		CompatibleOS: oses,
		Provenance:   r.Provenance,
		Installed:    r.Installed,
		Known:        r.Known,
		Stars:        &r.Stars,
		Source:       r.Source,
		Origin:       r.Origin,
		Confidence:   r.Confidence,
	}
}

// SearchResultDTOFromDiscovery renders one streamed discovery result. It builds
// the same model Lane A builds and hands it to the same mapper, so the stream
// cannot drift from GET /v0/search into a second shape the client would have to
// render differently.
//
// Installed follows the catalog alone, never Known. Discovery indexes every
// arrow it proves, so each pass makes its own results vault-known to the next
// one; taking Installed from Known would report an arrow the user merely
// browsed last week as one they have, and installed is exactly the field the
// re-query relies on to tell those apart.
//
// An arrow the catalog holds is reported installed and carries no provenance:
// discovery knows only that the catalog has it, not whether it was installed
// directly, pulled in as a dependency, or came from a followed collection.
// Claiming "seen" there would be a downgrade a merging client cannot detect.
//
// Everything else carries the seen provenance and the single ref discovery
// verified — matching how Lane A renders a vault row. A followed collection
// caches its arrows into the vault without catalog rows, so such an arrow is
// streamed as seen where Lane A would say collection; known stays true, which
// is what tells a merging client to keep the better row it already has.
func SearchResultDTOFromDiscovery(
	r discovery.Result,
) SearchResultDTO {
	provenance := models.ProvenanceSeen
	if r.InCatalog {
		provenance = ""
	}

	return SearchResultDTOFrom(models.SearchResult{
		Namespace:    r.Namespace,
		Name:         r.Arrow.Name,
		Description:  r.Arrow.Description,
		Tags:         r.Arrow.Tags,
		Media:        r.Arrow.Media,
		Versions:     discoveredVersions(r.Arrow.Namespace.Ref()),
		CompatibleOS: discoveredOS(r.Arrow.Targets),
		Provenance:   provenance,
		Installed:    r.InCatalog,
		Known:        r.Known(),
		Stars:        r.Stars,
		Source:       r.Source,
		Origin:       r.Arrow.Origin(),
		Confidence:   r.Arrow.Confidence(),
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

func discoveredOS(
	targets map[domain.OS]domain.Target,
) []domain.OS {
	oses := make([]domain.OS, 0, len(targets))
	for os := range targets {
		oses = append(oses, os)
	}
	slices.Sort(oses)
	return oses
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
