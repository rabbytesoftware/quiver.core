package recommendation_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/recommendation"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
)

func TestConfigFrom_HandsOverEverySetting(
	t *testing.T,
) {
	got := recommendation.ConfigFrom(config.Recommendation{
		Enabled:         true,
		RefreshInterval: "6h",
		CandidateBudget: 40,
		MinEntries:      3,
		Shelves: []config.RecommendationShelf{
			{ID: "empty", Title: "Empty", Limit: 1},
			{ID: "popular", Title: "Popular", Limit: 12, Sources: []config.RecommendationSource{
				{Host: "github.com", Sort: "stars", MinStars: 5, MaxStars: 500, PushedWithin: "720h"},
			}},
		},
	})

	assert.Equal(t, recommendation.Config{
		Enabled:         true,
		RefreshInterval: "6h",
		CandidateBudget: 40,
		MinEntries:      3,
		Shelves: []recommendation.ShelfConfig{
			{ID: "empty", Title: "Empty", Limit: 1, Sources: []recommendation.SourceConfig{}},
			{ID: "popular", Title: "Popular", Limit: 12, Sources: []recommendation.SourceConfig{
				{Host: "github.com", Sort: "stars", MinStars: 5, MaxStars: 500, PushedWithin: "720h"},
			}},
		},
	}, got)
}
