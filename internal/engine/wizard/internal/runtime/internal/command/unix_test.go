//go:build darwin || linux

package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

func TestLaunched_TheWayAUnixShellWritesThem(
	t *testing.T,
) {
	t.Setenv("QUIVER_WORDS_BROWSER", "/opt/browser/browser")

	assert.Equal(t, []string{"/opt/browser/browser", "x"}, command.Launched("$QUIVER_WORDS_BROWSER 'x'"))
	assert.Equal(t, []string{"/opt/browser/browser"}, command.Launched(`"${QUIVER_WORDS_BROWSER}"`))
	assert.Equal(t, []string{"/opt/a browser", "/opt/a", "browser"}, command.Launched(`/opt/a\ browser`))
}
