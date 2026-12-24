package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

const (
	cancelGrace = 5 * time.Second
	followPoll  = 100 * time.Millisecond
	stillGoing  = -1
)

type baseProcess struct {
	cmd      *exec.Cmd
	open     Open
	patience time.Duration
	isApart  func(
		entry proclist.Entry,
	) bool
	started domainRuntime.Process
	known   chan struct{}
	moved   chan domainRuntime.Process
	done    chan struct{}

	isFirstOver atomic.Bool
	isKilled    atomic.Bool

	mu       sync.RWMutex
	exitCode int
}

func New(
	ctx context.Context,
	config *models.Config,
	family domainRuntime.Family,
	identify Identify,
	open Open,
) (Process, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	p := newBaseProcess(ctx, config, open)
	p.started.Family = family
	if err := p.start(ctx, identify); err != nil {
		return nil, err
	}
	return p, nil
}

func newBaseProcess(
	ctx context.Context,
	config *models.Config,
	open Open,
) *baseProcess {
	p := &baseProcess{
		cmd:      commandOf(ctx, config),
		open:     open,
		patience: config.Patience,
		isApart:  config.IsApart,
		known:    make(chan struct{}),
		moved:    make(chan domainRuntime.Process, 1),
		done:     make(chan struct{}),
		exitCode: stillGoing,
	}
	p.cmd.Cancel = func() error { return p.kill(ctx) }
	return p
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
	ctx context.Context,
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
	p.started.ProcessID, p.started.Group = identity, identity.PID
	release, err := hold(p.started)
	if err != nil {
		slog.WarnContext(ctx, "wizard: what a program starts can be told only by who started it", "pid", identity.PID, "err", err)
	}
	go p.watchExit(ctx, release)
	return nil
}

func (p *baseProcess) kill(
	ctx context.Context,
) error {
	<-p.known
	if p.patience > 0 && p.isFirstOver.Load() && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil
	}
	p.isKilled.Store(true)
	err := p.open(p.started).Signal(domainstep.SignalKindKill)
	if errors.Is(err, program.ErrNotRunning) {
		return nil
	}
	return err
}

func (p *baseProcess) Started() domainRuntime.Process {
	return p.started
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
	moved func(
		process domainRuntime.Process,
	),
) error {
	for {
		isOver, err := p.next(ctx, moved)
		if isOver {
			return err
		}
	}
}

func (p *baseProcess) next(
	ctx context.Context,
	moved func(
		process domainRuntime.Process,
	),
) (isOver bool, err error) {
	select {
	case <-p.done:
		return true, nil
	case process := <-p.moved:
		moved(process)
		return false, nil
	case <-ctx.Done():
		return true, p.afterItsTime(ctx)
	}
}

func (p *baseProcess) afterItsTime(
	ctx context.Context,
) error {
	if p.isOverWithoutUs() && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil
	}
	return ctx.Err()
}

func (p *baseProcess) isOverWithoutUs() bool {
	timer := time.NewTimer(cancelGrace)
	defer timer.Stop()
	select {
	case <-p.done:
		return !p.isKilled.Load()
	case <-timer.C:
		return false
	}
}

func (p *baseProcess) watchExit(
	ctx context.Context,
	release func(),
) {
	defer release()
	if err := awaitFirst(p.started.PID); err != nil {
		slog.WarnContext(ctx, "wizard: the end of a program is looked for instead of waited for", "pid", p.started.PID, "err", err)
	}
	p.isFirstOver.Store(true)
	p.awaitRest(ctx)
	_ = p.cmd.Wait()

	p.mu.Lock()
	defer p.mu.Unlock()
	p.exitCode = p.cmd.ProcessState.ExitCode()
	close(p.done)
}

func (p *baseProcess) awaitRest(
	ctx context.Context,
) {
	all := p.open(p.started)
	if p.patience <= 0 {
		all.Follow(context.WithoutCancel(ctx), followPoll, p.move)
		return
	}

	rest := all.Without(p.isApart)
	if rest.Linger(ctx, followPoll, p.patience, p.move) {
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		all.Follow(context.WithoutCancel(ctx), followPoll, p.move)
		return
	}
	for _, entry := range rest.Rest() {
		slog.InfoContext(ctx, "wizard: a step goes on without a program it started", "pid", entry.PID, "name", entry.Name)
	}
}

func (p *baseProcess) move(
	process domainRuntime.Process,
) {
	select {
	case <-p.moved:
	default:
	}
	p.moved <- process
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
