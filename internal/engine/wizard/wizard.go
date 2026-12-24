package wizard

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/attachment"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/probe"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runner"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/sighting"
	stepdeps "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/dependencies"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
	stepexpose "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/expose"
)

type (
	Event      = models.Event
	EventKind  = models.EventKind
	Execution  = models.Execution
	RunRequest = models.RunRequest
	PathStatus = shelf.PathStatus

	DetectRequest = models.DetectRequest
	Detection     = models.Detection
)

const (
	EventKindStepStarted   = models.EventKindStepStarted
	EventKindStepCompleted = models.EventKindStepCompleted
	EventKindStepFailed    = models.EventKindStepFailed
	EventKindPID           = models.EventKindPID
	EventKindEnded         = models.EventKindEnded
	EventKindSurface       = models.EventKindSurface
	EventKindSurfaceClosed = models.EventKindSurfaceClosed
)

var (
	ErrUnknownStepType = models.ErrUnknownStepType
	ErrShuttingDown    = models.ErrShuttingDown
	ErrVacuousProbe    = models.ErrVacuousProbe

	// ErrChecksumMismatch is what a failed fetch step's event carries when the
	// downloaded content did not match the checksum its manifest declares.
	ErrChecksumMismatch = stepdownload.ErrChecksumMismatch
)

const (
	attachPoll  = time.Second
	endPatience = 30 * time.Second
)

type Wizard interface {
	Start(
		ctx context.Context,
		req RunRequest,
	) Execution

	Probe(
		ctx context.Context,
		req RunRequest,
	) error

	Shutdown(
		ctx context.Context,
	) error

	ProcessAlive(pid int) bool

	IsSameProcess(
		pid int,
		startedAt time.Time,
	) bool

	Attach(
		ctx context.Context,
		pid int,
		startedAt time.Time,
	) Execution

	Detect(
		ctx context.Context,
		requests []DetectRequest,
	) ([]Detection, error)

	EndProcess(
		ctx context.Context,
		pid int,
	) error

	PathStatus(
		ctx context.Context,
	) (PathStatus, error)
	SetupPath(
		ctx context.Context,
	) (PathStatus, error)
}

type wizard struct {
	runner       runner.Runner
	runtime      wizrt.Runtime
	shelf        shelf.Shelf
	ticker       wizrt.Ticker
	shutdownCtx  context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	shutdownOnce sync.Once
	done         chan struct{}
	mu           sync.Mutex
	shutting     bool
}

type options struct {
	shelf  []shelf.Option
	ticker wizrt.Ticker
}

type Option func(*options)

// WithSandboxHome keeps every entry the wizard exposes, and the PATH it
// reports, inside home instead of the user's real home directory.
func WithSandboxHome(
	home string,
) Option {
	return func(o *options) { o.shelf = append(o.shelf, shelf.WithSandboxHome(home)) }
}

func WithTicker(
	ticker func(every time.Duration) (<-chan time.Time, func()),
) Option {
	return func(
		o *options,
	) {
		o.ticker = ticker
	}
}

func New(
	depExec stepdeps.Executor,
	extractMaxBytes int64,
	opts ...Option,
) (Wizard, error) {
	cfg := options{ticker: wizrt.NewTicker}
	for _, opt := range opts {
		opt(&cfg)
	}

	rt, err := wizrt.New(cfg.ticker)
	if err != nil {
		return nil, err
	}
	sh := shelf.New(cfg.shelf...)

	shutdownCtx, cancel := context.WithCancel(context.Background())

	return &wizard{
		runner:      runner.New(rt, sh, depExec, extractMaxBytes),
		runtime:     rt,
		shelf:       sh,
		ticker:      cfg.ticker,
		shutdownCtx: shutdownCtx,
		cancel:      cancel,
		done:        make(chan struct{}),
	}, nil
}

func (w *wizard) Start(
	ctx context.Context,
	req RunRequest,
) Execution {
	exec := models.NewExecution()
	oneShot := req.Beside || IsOneShotMethod(req.Method) || slices.ContainsFunc(req.Steps, domainstep.OpensSurface)
	if !w.enter(oneShot) {
		exec.Finish(domainRuntime.ExecutionOutcomeCancelled)
		return exec
	}

	run := w.runSupervised
	if oneShot {
		run = w.runOneShot
	}
	go run(ctx, req, exec)

	return exec
}

func (w *wizard) enter(
	awaited bool,
) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.shutting {
		return false
	}
	if awaited {
		w.wg.Add(1)
	}
	return true
}

func (w *wizard) runOneShot(
	ctx context.Context,
	req RunRequest,
	exec *models.ExecutionImpl,
) {
	defer w.wg.Done()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(w.shutdownCtx, cancel)
	defer stop()

	exec.Finish(w.runner.Run(runCtx, req, exec))
}

func (w *wizard) runSupervised(
	ctx context.Context,
	req RunRequest,
	exec *models.ExecutionImpl,
) {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	exec.Finish(w.runner.Run(runCtx, req, exec))
}

func (w *wizard) Probe(
	ctx context.Context,
	req RunRequest,
) error {
	if err := probe.Check(req); err != nil {
		return err
	}

	if !w.enter(true) {
		return ErrShuttingDown
	}
	defer w.wg.Done()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(w.shutdownCtx, cancel)
	defer stop()

	return probe.Probe(runCtx, req, w.runner.Execute)
}

// IsOneShotMethod reports whether method is one of the four one-shot
// lifecycle methods the wizard cancels on shutdown and waits for in
// Shutdown. Every other method name — including _execute and any
// manifest-defined custom method — is a supervised process expected to
// survive the daemon's own shutdown. Exported so a test harness that must
// distinguish the same two cases (e.g. deciding which spawned processes it
// is responsible for cleaning up itself) does not need to duplicate this
// whitelist.
func IsOneShotMethod(method string) bool {
	switch method {
	case domain.MethodInstall, domain.MethodUninstall, domain.MethodUpdate, domain.MethodStop:
		return true
	default:
		return false
	}
}

// Plan returns the steps a run of method executes for arrow on os: steps, plus
// the ones the wizard adds to expose the target's entries on install and update
// and to remove them first on uninstall.
func Plan(
	method string,
	arrow *domain.Arrow,
	os domain.OS,
	steps []domainstep.Step,
) []domainstep.Step {
	return stepexpose.Plan(method, arrow.Targets[os].Expose, arrow.Media.Icon, steps)
}

func (w *wizard) ProcessAlive(pid int) bool {
	return w.runtime.ProcessAlive(pid)
}

func (w *wizard) IsSameProcess(
	pid int,
	startedAt time.Time,
) bool {
	return w.runtime.IsSame(pid, startedAt)
}

func (w *wizard) EndProcess(
	ctx context.Context,
	pid int,
) error {
	return w.runtime.End(ctx, pid, endPatience)
}

func (w *wizard) Attach(
	ctx context.Context,
	pid int,
	startedAt time.Time,
) Execution {
	exec := models.NewExecution()
	if !w.enter(true) {
		exec.Release()
		return exec
	}
	go w.follow(ctx, w.runtime.Watch(pid, startedAt), exec)
	return exec
}

func (w *wizard) follow(
	ctx context.Context,
	running func() bool,
	exec *models.ExecutionImpl,
) {
	defer w.wg.Done()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(w.shutdownCtx, cancel)
	defer stop()
	ticks, stopTicks := w.ticker(attachPoll)
	defer stopTicks()

	if !attachment.Attachment(ctx, running, ticks) {
		exec.Release()
		return
	}
	exec.Finish(domainRuntime.ExecutionOutcomeUnknown)
}

func (w *wizard) Detect(
	ctx context.Context,
	requests []DetectRequest,
) ([]Detection, error) {
	if len(requests) == 0 {
		return nil, nil
	}
	running, err := w.runtime.Programs(ctx)
	if err != nil {
		return nil, fmt.Errorf("wizard: detect: %w", err)
	}

	var found []Detection
	for _, request := range requests {
		found = w.appendDetection(ctx, found, running, request)
	}
	return found, nil
}

func (w *wizard) appendDetection(
	ctx context.Context,
	found []Detection,
	running []wizrt.Program,
	request DetectRequest,
) []Detection {
	program, ok := sighting.Sighting(running, w.shelf.Programs(ctx, request.WorkDir, request.Desktop))
	if !ok {
		return found
	}
	return append(found, Detection{Namespace: request.Namespace, PID: program.PID, StartedAt: program.StartedAt})
}

func (w *wizard) PathStatus(
	ctx context.Context,
) (PathStatus, error) {
	return w.shelf.PathStatus(ctx)
}

func (w *wizard) SetupPath(
	ctx context.Context,
) (PathStatus, error) {
	return w.shelf.SetupPath(ctx)
}

func (w *wizard) Shutdown(
	ctx context.Context,
) error {
	w.shutdownOnce.Do(func() {
		w.mu.Lock()
		w.shutting = true
		w.cancel()
		w.mu.Unlock()
		go func() {
			w.wg.Wait()
			close(w.done)
		}()
	})

	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
