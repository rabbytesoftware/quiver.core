//go:build darwin || linux

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	waitsForTheWord = `read -r QUIVER_GO <&3 || exit 1; exec 3<&-; exec "$@"`
	theWord         = "go\n"
)

type leash struct {
	hears *os.File
	says  *os.File
}

func newLeash(
	cmd *exec.Cmd,
) (*leash, error) {
	if err := findable(cmd); err != nil {
		return nil, err
	}
	shell, err := exec.LookPath("sh")
	if err != nil {
		return nil, err
	}
	hears, says, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Path, cmd.Args = shell, append([]string{"sh", "-c", waitsForTheWord, "sh"}, cmd.Args...)
	cmd.ExtraFiles = []*os.File{hears}
	return &leash{hears: hears, says: says}, nil
}

func findable(
	cmd *exec.Cmd,
) error {
	program := cmd.Path
	if !filepath.IsAbs(program) {
		program = filepath.Join(cmd.Dir, program)
	}
	program, err := filepath.Abs(program)
	if err != nil {
		return errors.Join(cmd.Err, err)
	}
	_, err = exec.LookPath(program)
	return errors.Join(cmd.Err, err)
}

func (l *leash) hold(
	_ domainRuntime.Process,
) error {
	return nil
}

func (l *leash) letRun(
	pid int,
) error {
	_, err := l.says.WriteString(theWord)
	if err != nil && !errors.Is(err, syscall.EPIPE) {
		return fmt.Errorf("process: let %d run: %w", pid, err)
	}
	return nil
}

func (l *leash) listened() {
	_ = l.hears.Close()
}

func (l *leash) release() {
	_ = errors.Join(l.hears.Close(), l.says.Close())
}
