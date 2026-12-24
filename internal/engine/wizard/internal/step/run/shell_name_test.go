package run

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsShellName(
	t *testing.T,
) {
	testCases := map[string]bool{
		"REF":                      true,
		"_game_port_2":             true,
		"":                         false,
		"2ND":                      false,
		"GAME-PORT":                false,
		"github.com/acme/lib.TOOL": false,
		"é":                        false,
	}
	for name, want := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, want, isShellName(name))
		})
	}
}
