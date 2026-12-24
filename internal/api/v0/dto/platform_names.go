package dto

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func platformNames(
	oses []domain.OS,
) []string {
	names := make([]string, 0, len(oses))
	for _, os := range oses {
		names = append(names, string(os))
	}
	return names
}
