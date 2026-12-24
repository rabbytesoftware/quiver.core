//go:build darwin || linux

package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

const (
	waitsForTheWord = "(read -r go <&3) || exit 1; exec 3<&-\n"
	theWord         = "go\n"
)

type leash struct {
	hears *os.File
	says  *os.File
}

func newLeash(
	cmd *exec.Cmd,
	config *models.Config,
) (*leash, error) {
	if !config.ShellWrap {
		return &leash{}, nil
	}
	hears, says, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	line := len(cmd.Args) - 1
	cmd.Args[line] = waitsForTheWord + cmd.Args[line]
	cmd.ExtraFiles = []*os.File{hears}
	return &leash{hears: hears, says: says}, nil
}

func (l *leash) hold(
	_ domainRuntime.Process,
) error {
	return nil
}

func (l *leash) letRun(
	pid int,
) error {
	if l.says == nil {
		return nil
	}
	_, err := l.says.WriteString(theWord)
	if err != nil && !errors.Is(err, syscall.EPIPE) {
		return fmt.Errorf("process: let %d run: %w", pid, err)
	}
	return nil
}

func (l *leash) start(
	_ context.Context,
	cmd *exec.Cmd,
) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = l.hears.Close()
	return nil
}

func (l *leash) collect(
	cmd *exec.Cmd,
) {
	_ = cmd.Wait()
}

func (l *leash) release() {
	_ = errors.Join(l.hears.Close(), l.says.Close())
}
