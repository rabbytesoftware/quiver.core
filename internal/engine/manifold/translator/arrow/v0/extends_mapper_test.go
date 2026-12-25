package v0

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMap_Extends(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		written string
		want    *domain.Extends
	}{
		{name: "a whole arrow"},
		{
			name:    "an extension",
			written: "extends: {arrow: github.com/char2cs/crowbar, type: theme}\n",
			want:    &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow, _, err := Map([]byte(tc.written + "targets: {\"*\": {}}\n"))

			require.NoError(t, err)
			assert.Equal(t, tc.want, arrow.Extends)
		})
	}
}
