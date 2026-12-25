package index

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

func TestArrowIndexRow_TableName(
	t *testing.T,
) {
	assert.Equal(t, "vault_arrows", arrowIndexRow{}.TableName())
}

func TestArrowIndexRow_KeepsTheGenerator(
	t *testing.T,
) {
	here := map[domain.OS]assessment.Assessment{domain.CurrentOS(): {Confidence: "high"}}
	testCases := []struct {
		name  string
		given *domain.ArrowGenerator
	}{
		{name: "a declared arrow has none"},
		{name: "without this machine", given: &domain.ArrowGenerator{Name: "fletcher", Confidence: "medium"}},
		{name: "with this machine", given: &domain.ArrowGenerator{Name: "fletcher", Confidence: "medium", Platforms: here}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			row := arrowIndexRow{}

			row.setGenerator(tc.given)

			assert.Equal(t, tc.given, row.generator())
		})
	}
}
