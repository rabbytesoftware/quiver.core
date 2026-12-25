package ranking

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

const (
	exactNameBoost   = 2.0
	followedBoost    = 0.5
	starBoostMax     = 0.3
	starBoostDecades = 5.0
)

type Scored struct {
	Result models.SearchResult
	Score  float64
}

func PositionScores(
	n int,
) []float64 {
	scores := make([]float64, n)
	for i := range scores {
		scores[i] = float64(n - 1 - i)
	}
	return scores
}

func Normalise(
	scores []float64,
) []float64 {
	out := make([]float64, len(scores))
	if len(scores) == 0 {
		return out
	}

	lowest, highest := scores[0], scores[0]
	for _, s := range scores[1:] {
		lowest = math.Min(lowest, s)
		highest = math.Max(highest, s)
	}

	span := highest - lowest
	if span == 0 {
		return slices.Repeat([]float64{1}, len(scores))
	}
	for i, s := range scores {
		out[i] = (s - lowest) / span
	}
	return out
}

func ApplyBoosts(
	base float64,
	r models.SearchResult,
	query string,
	followed bool,
) float64 {
	score := base
	if strings.EqualFold(strings.TrimSpace(query), r.Name) {
		score += exactNameBoost
	}
	if followed {
		score += followedBoost
	}
	return score + starBoost(r.Stars)
}

func starBoost(
	stars *int,
) float64 {
	if stars == nil {
		return 0
	}
	return starBoostMax * math.Min(1, math.Log10(1+float64(*stars))/starBoostDecades)
}

func Sort(
	items []Scored,
) {
	slices.SortStableFunc(items, func(
		a Scored,
		b Scored,
	) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Result.Namespace, b.Result.Namespace))
	})
}
