package shelfconfig

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/recommendation"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
)

func ShelfConfig(
	settings config.Recommendation,
) recommendation.Config {
	return recommendation.Config{
		Enabled:         settings.Enabled,
		RefreshInterval: settings.RefreshInterval,
		CandidateBudget: settings.CandidateBudget,
		MinEntries:      settings.MinEntries,
		Shelves:         shelves(settings.Shelves),
	}
}

func shelves(
	configured []config.RecommendationShelf,
) []recommendation.ShelfConfig {
	converted := make([]recommendation.ShelfConfig, 0, len(configured))
	for _, shelf := range configured {
		converted = append(converted, recommendation.ShelfConfig{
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
) []recommendation.SourceConfig {
	converted := make([]recommendation.SourceConfig, 0, len(configured))
	for _, source := range configured {
		converted = append(converted, recommendation.SourceConfig{
			Host:         source.Host,
			Sort:         source.Sort,
			MinStars:     source.MinStars,
			MaxStars:     source.MaxStars,
			PushedWithin: source.PushedWithin,
		})
	}
	return converted
}
