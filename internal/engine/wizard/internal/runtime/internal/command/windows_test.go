//go:build windows

package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

func TestLaunched_TheWayCmdWritesThem(
	t *testing.T,
) {
	t.Setenv("QUIVER_WORDS_FOLDER", `C:\Browser`)

	assert.Equal(t, []string{`C:\Browser\browser.exe`}, command.Launched(`"%QUIVER_WORDS_FOLDER%\browser.exe"`))
	assert.Equal(t, []string{"it's"}, command.Launched("it's a^&b"))
}

func TestLaunched_CmdHasNoCommentsAndNoDocuments(
	t *testing.T,
) {
	assert.Equal(t, []string{"#app", "firefox"}, command.Launched("#app & firefox # x"))
	assert.Equal(t, []string{"sort", "firefox"}, command.Launched("sort < a & firefox"))
}
