package osmatch

import (
	"path"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
)

func Matches(
	key string,
	os domain.OS,
) bool {
	if key == "*" {
		return true
	}
	matched, err := path.Match(key, string(os))
	return err == nil && matched
}

func Specificity(
	key string,
) int {
	if key == "*" {
		return 1
	}
	if strings.Contains(key, "*") {
		return 2
	}
	return 3
}

func Value[T any](
	o step.Overrideable[T],
	os domain.OS,
) (T, error) {
	bestRank := -1
	bestKey := ""
	tieKey := ""
	var bestVal T

	for key, val := range o.OSArch {
		if !Matches(key, os) {
			continue
		}
		rank := Specificity(key)
		if rank == bestRank {
			tieKey = key
		}
		if rank <= bestRank {
			continue
		}
		bestRank, bestKey, tieKey, bestVal = rank, key, "", val
	}

	if tieKey != "" {
		var zero T
		return zero, &models.AmbiguousTargetError{Key1: bestKey, Key2: tieKey, OS: string(os)}
	}
	if bestRank >= 0 {
		return bestVal, nil
	}
	return o.Default, nil
}
