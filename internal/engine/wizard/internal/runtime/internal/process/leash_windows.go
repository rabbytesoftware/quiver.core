//go:build windows

package process

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/job"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

type leash struct {
	ours    *job.Job
	named   *job.Job
	thread  windows.Handle
	over    chan struct{}
	watched chan struct{}
}

func newLeash(
	_ *exec.Cmd,
	_ *models.Config,
) (*leash, error) {
	ours, err := job.EndingWithUs()
	if err != nil {
		return nil, err
	}
	return &leash{ours: ours, over: make(chan struct{}), watched: make(chan struct{})}, nil
}

func (l *leash) start(
	ctx context.Context,
	cmd *exec.Cmd,
) error {
	begun, err := spawn(cmd, l.ours.Handle())
	if err != nil {
		return err
	}
	cmd.Process, l.thread = begun.process, begun.thread
	go l.watch(ctx, cmd)
	return nil
}

func (l *leash) watch(
	ctx context.Context,
	cmd *exec.Cmd,
) {
	defer close(l.watched)
	select {
	case <-ctx.Done():
		_ = cmd.Cancel()
	case <-l.over:
	}
}

func (l *leash) hold(
	process domainRuntime.Process,
) error {
	named, err := job.Open(process.ProcessID)
	if err != nil {
		return err
	}
	l.named = named
	return named.Take(process.PID)
}

func (l *leash) letRun(
	pid int,
) error {
	_, resumeErr := windows.ResumeThread(l.thread)
	err := errors.Join(resumeErr, l.ours.LetOutlive())
	if err != nil && !hasEnded(pid) {
		return fmt.Errorf("process: let %d run: %w", pid, err)
	}
	return nil
}

func (l *leash) collect(
	cmd *exec.Cmd,
) {
	_ = cmd.Wait()
	close(l.over)
	<-l.watched
}

func (l *leash) release() {
	l.ours.Close()
	if l.named != nil {
		l.named.Close()
	}
	if l.thread != 0 {
		_ = windows.CloseHandle(l.thread)
	}
}
