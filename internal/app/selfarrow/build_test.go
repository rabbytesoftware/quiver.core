package selfarrow

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuild_IsStamped(
	t *testing.T,
) {
	for version, want := range map[string]bool{"": false, "dev": false, "stable-26.5": true} {
		assert.Equal(t, want, Build{Version: version}.isStamped(), version)
	}
}
