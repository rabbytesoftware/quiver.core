package output

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMethod_LifecycleNames_AreShownWithoutTheMark(
	t *testing.T,
) {
	tests := map[string]string{
		"install": "_install", "uninstall": "_uninstall", "update": "_update",
		"execute": "_execute", "stop": "_stop", "backup": "backup", "_backup": "_backup",
	}

	for name, kept := range tests {
		assert.Equal(t, kept, stored(name))
		assert.Equal(t, kept, stored(kept))
		assert.Equal(t, name, shown(kept))
	}
}
