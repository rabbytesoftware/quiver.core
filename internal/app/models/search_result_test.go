package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

func TestFoundStars(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		count int
		want  *int
	}{
		{name: "learned", count: 42, want: new(42)},
		{name: "0 is never learned", count: 0},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, models.FoundStars(tc.count))
		})
	}
}
