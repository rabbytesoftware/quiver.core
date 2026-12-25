package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

const (
	followPoll = 100 * time.Millisecond
	stillGoing = -1
)

type baseProcess struct {
	cmd        *exec.Cmd
	await      func() error
	awaitFirst func(
		pid int,
	) error
	endAlone func(
		first *os.Process,
	) error
	config   *models.Config
	held     *leash
	open     Open
	patience time.Duration
	grace    time.Duration
	isApart  func(
		entry proclist.Entry,
	) bool
	record func(
		process domainRuntime.Process,
	) error
	started domainRuntime.Process
	within  func(
		ctx context.Context,
	) context.Context
	unwatch func() bool
	ended   chan struct{}
	moved   chan domainRuntime.Process
	done    chan struct{}
	left    []domainRuntime.ProcessID

	isKilled atomic.Bool

	mu          sync.RWMutex
	isFirstOver bool
	current     domainRuntime.Process
	exitCode    int
}

func New(
	ctx context.Context,
	config *models.Config,
	family domainRuntime.Family,
	identify Identify,
	open Open,
	grace time.Duration,
) (Process, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	p := newBaseProcess(ctx, config, open, grace)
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
	grace time.Duration,
) *baseProcess {
	cmd := commandOf(ctx, config)
	return &baseProcess{
		cmd:        cmd,
		await:      cmd.Wait,
		awaitFirst: awaitFirst,
		endAlone:   endAlone,
		config:     config,
		open:       open,
		patience:   config.Patience,
		grace:      grace,
		isApart:    config.IsApart,
		record:     config.Record,
		within:     config.Within,
		ended:      make(chan struct{}),
		moved:      make(chan domainRuntime.Process, 1),
		done:       make(chan struct{}),
		exitCode:   stillGoing,
	}
}

func commandOf(
	ctx context.Context,
	config *models.Config,
) *exec.Cmd {
	args := argsOf(config)
	cmd := exec.CommandContext(context.WithoutCancel(ctx), args[0], args[1:]...)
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
	if err := ctx.Err(); err != nil {
		return err
	}
	held, err := newLeash(p.cmd)
	if err != nil {
		return fmt.Errorf("process: start: %w", err)
	}
	if err := held.start(p.cmd); err != nil {
		held.release()
		return fmt.Errorf("process: start: %w", err)
	}

	p.held = held
	if err := p.meet(ctx, identify, held); err != nil {
		defer held.release()
		return p.giveUp(err)
	}
	running := p.within(ctx)
	p.watch(running)
	go p.watchExit(running, held.release)
	return nil
}

func (p *baseProcess) meet(
	ctx context.Context,
	identify Identify,
	held *leash,
) error {
	identity, err := identify(p.cmd.Process.Pid)
	if err != nil {
		return fmt.Errorf("process: identify: %w", err)
	}
	p.started.ProcessID, p.started.Group = identity, identity.PID
	p.current = p.started
	if err := held.hold(p.started); err != nil {
		return fmt.Errorf("process: hold %d: %w", identity.PID, err)
	}
	if err := p.record(p.started); err != nil {
		return fmt.Errorf("process: record %d: %w", identity.PID, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return held.letRun(identity.PID)
}

func (p *baseProcess) giveUp(
	cause error,
) error {
	err := p.endFirst()
	if err != nil {
		go p.collect()
		return errors.Join(cause, err)
	}
	p.collect()
	return cause
}

func (p *baseProcess) watch(
	ctx context.Context,
) {
	p.unwatch = context.AfterFunc(ctx, func() {
		defer close(p.ended)
		p.kill(ctx)
	})
}

func (p *baseProcess) collect() {
	p.reap()
	p.awaitKill()
}

func (p *baseProcess) reap() {
	_ = p.await()
}

func (p *baseProcess) awaitKill() {
	isBeingKilled := p.unwatch != nil && !p.unwatch()
	if isBeingKilled {
		<-p.ended
	}
}

func (p *baseProcess) kill(
	ctx context.Context,
) {
	p.noteKilled(ctx)
	if !p.isKilled.Load() {
		return
	}
	process := p.latest()
	if err := p.end(ctx, process); err != nil {
		slog.WarnContext(ctx, "wizard: a program can't be ended", "pid", process.PID, "program", p.cmd.Path, "err", err)
	}
}

func (p *baseProcess) noteKilled(
	ctx context.Context,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	mayGoOn := p.patience > 0 && isToGoOnWithoutUs(ctx)
	isFirstOver := p.isFirstOver || hasEnded(p.started.PID)
	p.isKilled.Store(!mayGoOn || !isFirstOver)
	if mayGoOn && !isFirstOver {
		p.endFirstAlone(ctx)
	}
}

func (p *baseProcess) endFirstAlone(
	ctx context.Context,
) {
	refusal := p.endAlone(p.cmd.Process)
	isByItself := endsByItself(p.started.PID, p.grace)
	p.isKilled.Store(!isByItself)
	if refusal == nil || isByItself {
		return
	}
	slog.WarnContext(ctx, "wizard: the first process of a program can't be ended alone", "pid", p.started.PID, "err", refusal)
}

func (p *baseProcess) noteFirstOver() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isFirstOver = true
}

func (p *baseProcess) isToldOver() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.isFirstOver
}

func (p *baseProcess) openKnown(
	process domainRuntime.Process,
) program.Program {
	known := p.open(process)
	if p.isToldOver() {
		known.NoteFirstOver()
	}
	return known
}

func (p *baseProcess) end(
	ctx context.Context,
	process domainRuntime.Process,
) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.grace)
	defer cancel()
	running := p.openKnown(process)
	err := running.Signal(ctx, domainstep.SignalKindKill)
	if errors.Is(err, program.ErrNotRunning) {
		return nil
	}
	if err == nil {
		err = running.AwaitEnd(ctx, p.grace)
	}
	if err != nil {
		return fmt.Errorf("process: end %d: %w", process.PID, err)
	}
	return nil
}

func (p *baseProcess) endFirst() error {
	err := p.cmd.Process.Kill()
	if err == nil || errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return fmt.Errorf("process: end %d: %w", p.cmd.Process.Pid, err)
}

func isToGoOnWithoutUs(
	ctx context.Context,
) bool {
	return errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(context.Cause(ctx), shutdown.ErrEnding)
}

func (p *baseProcess) Left() []domainRuntime.ProcessID {
	select {
	case <-p.done:
		return p.left
	default:
		return p.stillThere()
	}
}

func (p *baseProcess) stillThere() []domainRuntime.ProcessID {
	all := p.openKnown(p.latest())
	all.Look()
	return all.Present()
}

func (p *baseProcess) latest() domainRuntime.Process {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.current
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
		return true, p.howItEnded(ctx)
	case process := <-p.moved:
		moved(process)
		return false, nil
	case <-ctx.Done():
		return true, p.howItEnded(ctx)
	}
}

func (p *baseProcess) howItEnded(
	ctx context.Context,
) error {
	if ctx.Err() == nil {
		return nil
	}
	<-p.done
	wentOnWithoutUs := !p.isKilled.Load() && isToGoOnWithoutUs(ctx)
	if wentOnWithoutUs {
		return nil
	}
	return ctx.Err()
}

func (p *baseProcess) watchExit(
	ctx context.Context,
	release func(),
) {
	defer release()
	defer close(p.done)
	told := make(chan struct{})
	go func() {
		defer close(told)
		p.learnEndOfFirst(ctx)
	}()
	if !p.isFirstGone(ctx, told) {
		p.leaveFirst(told)
		return
	}
	p.awaitRest(ctx)
	p.collectFirst()
}

func (p *baseProcess) learnEndOfFirst(
	ctx context.Context,
) {
	if err := p.awaitFirst(p.started.PID); err != nil {
		slog.WarnContext(ctx, "wizard: the end of a program is looked for instead of waited for", "pid", p.started.PID, "err", err)
		return
	}
	p.noteFirstOver()
}

func (p *baseProcess) isFirstGone(
	ctx context.Context,
	told <-chan struct{},
) bool {
	select {
	case <-told:
		return true
	case <-ctx.Done():
	}

	lingering, enough := context.WithCancel(context.WithoutCancel(ctx))
	defer enough()
	isOver := make(chan bool, 1)
	go func() { isOver <- p.open(p.latest()).Linger(lingering, followPoll, p.grace, tellNobody) }()
	select {
	case <-told:
		enough()
		<-isOver
		return true
	case isGone := <-isOver:
		if !p.isToldOver() && (!isGone || !hasEnded(p.started.PID)) {
			return false
		}
		<-told
		return true
	}
}

func tellNobody(
	domainRuntime.Process,
) {
}

func (p *baseProcess) noteExit(
	code int,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.exitCode = code
}

func (p *baseProcess) awaitRest(
	ctx context.Context,
) {
	if p.patience <= 0 {
		p.followAll(ctx)
		return
	}

	rest := p.openKnown(p.started).Without(p.isApart)
	isOver := rest.Linger(ctx, followPoll, p.patience, p.move)
	isCancelled := ctx.Err() != nil && !isToGoOnWithoutUs(ctx)
	isNobodyToGoOn := p.isKilled.Load() || (!isOver && isCancelled)
	if isNobodyToGoOn {
		p.followToTheEnd(ctx)
		return
	}
	p.left = rest.Present()
	for _, entry := range rest.Rest() {
		slog.InfoContext(ctx, "wizard: a step goes on without a program it started", "pid", entry.PID, "name", entry.Name)
	}
}

func (p *baseProcess) followAll(
	ctx context.Context,
) {
	all := p.openKnown(p.latest())
	if !all.Follow(ctx, followPoll, p.move) {
		p.followToTheEnd(ctx)
		return
	}
	p.left = all.Present()
}

func (p *baseProcess) followToTheEnd(
	ctx context.Context,
) {
	all := p.openKnown(p.latest())
	all.Linger(context.WithoutCancel(ctx), followPoll, p.grace, p.move)
	p.left = all.Present()
}

func (p *baseProcess) move(
	process domainRuntime.Process,
) {
	p.note(process)
	select {
	case <-p.moved:
	default:
	}
	p.moved <- process
}

func (p *baseProcess) note(
	process domainRuntime.Process,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current = process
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
