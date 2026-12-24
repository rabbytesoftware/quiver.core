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
	var best winner
	for key := range o.OSArch {
		best = best.against(key, os)
	}

	if best.tie != "" {
		var zero T
		return zero, &models.AmbiguousTargetError{Key1: best.key, Key2: best.tie, OS: string(os)}
	}
	if best.rank > 0 {
		return o.OSArch[best.key], nil
	}
	return o.Default, nil
}
