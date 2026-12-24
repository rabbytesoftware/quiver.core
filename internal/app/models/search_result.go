package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

// Provenance records why an arrow is known to this machine. The first three
// mirror the values the catalog read model stores; ProvenanceSeen is assigned
// to arrows that exist only in the vault index.
const (
	ProvenanceInstalled  = "installed"
	ProvenanceDependency = "dependency"
	ProvenanceCollection = "collection"
	ProvenanceSeen       = "seen"
)

type SearchQuery struct {
	Text  string
	OS    domain.OS
	Limit int

	Extends       domain.Namespace
	ExtensionType string
}

// CatalogHit is one catalog search match: the preferred manifest for a bare
// namespace, every ref known for it, and why it is in the catalog.
type CatalogHit struct {
	Namespace  domain.Namespace
	Metadata   domain.Arrow
	Versions   []domain.Arrow
	Refs       []string
	Provenance string
}

type SearchResult struct {
	Extension

	Namespace      domain.Namespace
	Name           string
	Description    string
	Tags           []string
	Media          domain.ArrowMedia
	Versions       []string
	CompatibleOS   []domain.OS
	Provenance     string
	Installed      bool
	Known          bool
	Stars          *int
	Source         string
	Origin         string
	Confidence     string
	HostConfidence string
}

func FoundStars(
	count int,
) *int {
	if count <= 0 {
		return nil
	}
	return &count
}
