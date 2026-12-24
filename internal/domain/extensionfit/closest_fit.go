package extensionfit

import "github.com/rabbytesoftware/quiver.core/internal/domain"

func ClosestFit(
	parents []domain.Arrow,
	extension domain.Arrow,
	platform domain.OS,
) (fewest []Problem) {
	fewest = ExtensionFit(domain.Arrow{}, extension, platform)
	for i, parent := range parents {
		problems := ExtensionFit(parent, extension, platform)
		if i == 0 || len(problems) < len(fewest) {
			fewest = problems
		}
	}
	return fewest
}
