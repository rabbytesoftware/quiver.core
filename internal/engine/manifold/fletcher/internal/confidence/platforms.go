package confidence

import (
	"maps"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
)

func generalWarnings(
	kept map[domain.OS]picker.Pick,
	dropped bool,
	rolling bool,
) (warnings []string) {
	if dropped || slices.ContainsFunc(slices.Collect(maps.Values(kept)), isMisnamed) {
		warnings = append(warnings, WarningNameMismatch)
	}
	if rolling {
		warnings = append(warnings, WarningUnpinnedRollingTag)
	}
	return warnings
}

func isMisnamed(
	pick picker.Pick,
) bool {
	return !pick.NameMatch
}

func assessPlatforms(
	kept map[domain.OS]picker.Pick,
	general []string,
) map[domain.OS]assessment.Assessment {
	platforms := make(map[domain.OS]assessment.Assessment, len(kept))
	for platform, pick := range kept {
		own := pickWarnings(platform, pick)
		platforms[platform] = assessment.Assessment{
			Confidence: string(levelOf(len(kept), slices.Concat(own, general))),
			Warnings:   own,
		}
	}
	return platforms
}

func platformWarnings(
	platforms map[domain.OS]assessment.Assessment,
) (warnings []string) {
	for _, assessed := range platforms {
		warnings = append(warnings, assessed.Warnings...)
	}
	return warnings
}
