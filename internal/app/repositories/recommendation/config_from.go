package recommendation

import (
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
)

func ConfigFrom(
	settings config.Recommendation,
) Config {
	return Config{
		Enabled:         settings.Enabled,
		RefreshInterval: settings.RefreshInterval,
		CandidateBudget: settings.CandidateBudget,
		MinEntries:      settings.MinEntries,
		Shelves:         shelves(settings.Shelves),
	}
}

func shelves(
	configured []config.RecommendationShelf,
) []ShelfConfig {
	converted := make([]ShelfConfig, 0, len(configured))
	for _, shelf := range configured {
		converted = append(converted, ShelfConfig{
			ID:      shelf.ID,
			Title:   shelf.Title,
			Limit:   shelf.Limit,
			Sources: sources(shelf.Sources),
		})
	}
	return converted
}

func sources(
	configured []config.RecommendationSource,
) []SourceConfig {
	converted := make([]SourceConfig, 0, len(configured))
	for _, source := range configured {
		converted = append(converted, SourceConfig{
			Host:         source.Host,
			Sort:         source.Sort,
			MinStars:     source.MinStars,
			MaxStars:     source.MaxStars,
			PushedWithin: source.PushedWithin,
		})
	}
	return converted
}
