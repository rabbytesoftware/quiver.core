//go:build darwin || linux

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
) (*leash, error) {
	if !isShellLine(cmd.Args) {
		return &leash{}, nil
	}
	hears, says, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Args[lineOfAShell] = waitsForTheWord + cmd.Args[lineOfAShell]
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
	cmd *exec.Cmd,
) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = l.hears.Close()
	return nil
}

func (l *leash) release() {
	_ = errors.Join(l.hears.Close(), l.says.Close())
}
