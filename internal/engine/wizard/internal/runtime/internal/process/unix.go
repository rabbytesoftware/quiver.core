//go:build darwin || linux

package process

import (
	"errors"
	"fmt"
	"strings"
	"syscall"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func argsOf(
	config *models.Config,
) []string {
	if !config.ShellWrap {
		return config.Command
	}
	return []string{"sh", "-c", strings.Join(config.Command, " ")}
}

func attributesOf(
	_ *models.Config,
) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func hold(
	_ domainRuntime.Process,
) (func(), error) {
	return func() {}, nil
}

func letRun(
	_ int,
) error {
	return nil
}

func (p *baseProcess) endAll() error {
	return errors.Join(endGroup(p.cmd.Process.Pid), p.endFirst())
}

func endGroup(
	group int,
) error {
	err := syscall.Kill(-group, syscall.SIGKILL)
	if err == nil || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return fmt.Errorf("process: end group %d: %w", group, err)
}
