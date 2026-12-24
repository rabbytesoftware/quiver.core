//go:build windows

package process

import (
	"errors"
	"fmt"
	"os/exec"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/job"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

type leash struct {
	job *job.Job
}

func newLeash(
	cmd *exec.Cmd,
	_ *models.Config,
) (*leash, error) {
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	return &leash{}, nil
}

func (l *leash) hold(
	process domainRuntime.Process,
) error {
	held, err := job.Open(process.ProcessID)
	if err != nil {
		return err
	}
	l.job = held
	return held.Take(process.PID)
}

func (l *leash) letRun(
	pid int,
) error {
	err := resumeAll(pid)
	if l.job != nil {
		err = errors.Join(err, l.job.LetOutlive())
	}
	if err != nil && !hasEnded(pid) {
		return fmt.Errorf("process: let %d run: %w", pid, err)
	}
	return nil
}

func (l *leash) listened() {}

func (l *leash) release() {
	if l.job != nil {
		l.job.Close()
	}
}
