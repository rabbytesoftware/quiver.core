package process

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

const (
	cancelGrace = 5 * time.Second
	stillGoing  = -1
)

type baseProcess struct {
	cmd      *exec.Cmd
	open     Open
	identity domainRuntime.ProcessID
	known    chan struct{}
	done     chan struct{}

	mu       sync.RWMutex
	exitCode int
}

func New(
	ctx context.Context,
	config *models.Config,
	identify Identify,
	open Open,
) (Process, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	p := &baseProcess{
		cmd:      commandOf(ctx, config),
		open:     open,
		known:    make(chan struct{}),
		done:     make(chan struct{}),
		exitCode: stillGoing,
	}
	p.cmd.Cancel = p.kill
	if err := p.start(identify); err != nil {
		return nil, err
	}
	return p, nil
}

func commandOf(
	ctx context.Context,
	config *models.Config,
) *exec.Cmd {
	args := argsOf(config)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = config.WorkDir
	cmd.SysProcAttr = attributesOf(config)
	if len(config.Env) > 0 {
		cmd.Env = append(cmd.Environ(), envMapToSlice(config.Env)...)
	}
	if config.Output != nil {
		cmd.Stdout = config.Output
		cmd.Stderr = config.Output
	}
	return cmd
}

func (p *baseProcess) start(
	identify Identify,
) error {
	defer close(p.known)
	if err := p.cmd.Start(); err != nil {
		return fmt.Errorf("process: start: %w", err)
	}

	identity, err := identify(p.cmd.Process.Pid)
	if err != nil {
		err = errors.Join(fmt.Errorf("process: identify: %w", err), p.cmd.Process.Kill())
		_ = p.cmd.Wait()
		return err
	}
	p.identity = identity
	go p.watchExit()
	return nil
}

func (p *baseProcess) kill() error {
	<-p.known
	err := p.open(domainRuntime.Process{ProcessID: p.identity}).Signal(domainstep.SignalKindKill)
	if errors.Is(err, program.ErrNotRunning) {
		return nil
	}
	return err
}

func (p *baseProcess) Identity() domainRuntime.ProcessID {
	return p.identity
}

func (p *baseProcess) ExitCode() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.exitCode
}

func (p *baseProcess) Done() <-chan struct{} {
	return p.done
}

func (p *baseProcess) Wait(
	ctx context.Context,
) error {
	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		p.awaitKilled()
		return ctx.Err()
	}
}

func (p *baseProcess) awaitKilled() {
	timer := time.NewTimer(cancelGrace)
	defer timer.Stop()
	select {
	case <-p.done:
	case <-timer.C:
	}
}

func (p *baseProcess) watchExit() {
	_ = p.cmd.Wait()

	p.mu.Lock()
	defer p.mu.Unlock()
	p.exitCode = p.cmd.ProcessState.ExitCode()
	close(p.done)
}

func envMapToSlice(
	env map[string]string,
) []string {
	if env == nil {
		return nil
	}
	slice := make([]string, 0, len(env))
	for k, v := range env {
		slice = append(slice, fmt.Sprintf("%s=%s", k, v))
	}
	return slice
}
