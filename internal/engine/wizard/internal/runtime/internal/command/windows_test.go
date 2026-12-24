//go:build windows

package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

func TestWords_TheWayCmdWritesThem(
	t *testing.T,
) {
	t.Setenv("QUIVER_WORDS_FOLDER", `C:\Browser`)

	assert.Equal(t, []string{`C:\Browser\browser.exe`}, command.Words(`"%QUIVER_WORDS_FOLDER%\browser.exe"`))
	assert.Equal(t, []string{"it's", "a&b"}, command.Words("it's a^&b")[:2])
}
