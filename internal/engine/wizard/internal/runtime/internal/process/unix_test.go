//go:build darwin || linux

package process

import (
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func TestArgsOf_OnlyAWrappedCommandGoesThroughTheShell(
	t *testing.T,
) {
	config := models.NewConfig([]string{"echo", "one && echo two"})
	assert.Equal(t, []string{"echo", "one && echo two"}, argsOf(config))

	config.ShellWrap = true
	assert.Equal(t, []string{"sh", "-c", "echo one && echo two"}, argsOf(config))
}

func TestAttributesOf_EveryProgramLeadsAGroupOfItsOwn(
	t *testing.T,
) {
	assert.Equal(t, &syscall.SysProcAttr{Setpgid: true}, attributesOf(models.NewConfig(nil)))
}
