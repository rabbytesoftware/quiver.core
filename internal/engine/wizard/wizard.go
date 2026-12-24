package wizard

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/probe"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runner"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	stepdeps "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/dependencies"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
	stepexpose "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/expose"
)

// Re-exports from internal/models — public API of the wizard package.
type (
	Event      = models.Event
	EventKind  = models.EventKind
	Execution  = models.Execution
	RunRequest = models.RunRequest
	PathStatus = shelf.PathStatus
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

	ErrNoApp = shelf.ErrNoApp
)

type Wizard interface {
	// Start executes req.Steps in a background goroutine and returns immediately.
	// Events are delivered on the returned Execution; the goroutine exits when all
	// steps finish or ctx is cancelled.
	Start(
		ctx context.Context,
		req RunRequest,
	) Execution

	// Probe runs req.Steps on the calling goroutine and returns nil only when
	// every one of them succeeded. It is the ask-a-question counterpart to
	// Start: no goroutine, no Execution, no events, no PID reporting and no
	// supervision — the answer is the return value, and the first failing step
	// is the answer. req.Method is ignored; a probe is not a lifecycle method
	// and can never be invoked as one.
	//
	// It is shutdown-aware exactly as the one-shot lifecycle methods are: a
	// probe that arrives once Shutdown has begun is refused with
	// ErrShuttingDown, and one already running is cancelled and waited for.
	// That is the whole reason this is not simply a helper over Start —
	// IsOneShotMethod would classify a probe as a supervised process and leave
	// it running past the daemon's own shutdown.
	Probe(
		ctx context.Context,
		req RunRequest,
	) error

	// Shutdown cancels every active one-shot execution (_install, _uninstall,
	// _update, _stop) and waits for those goroutines to exit. It neither
	// cancels nor waits for an _execute or custom-method execution — those
	// are supervised processes meant to outlive the daemon's own shutdown.
	// If ctx expires before every one-shot goroutine finishes, Shutdown
	// returns ctx.Err() but cleanup continues in the background.
	Shutdown(
		ctx context.Context,
	) error

	// ProcessAlive reports whether the process with the given PID is still running.
	ProcessAlive(pid int) bool

	PathStatus(
		ctx context.Context,
	) (PathStatus, error)
	SetupPath(
		ctx context.Context,
	) (PathStatus, error)
	HasApp(
		ctx context.Context,
		workdir string,
	) (bool, error)
}

type wizard struct {
	runner       runner.Runner
	runtime      wizrt.Runtime
	shelf        shelf.Shelf
	shutdownCtx  context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	shutdownOnce sync.Once
	done         chan struct{}
	mu           sync.Mutex
	shutting     bool
}

type options struct {
	shelf []shelf.Option
}

type Option func(*options)

// WithSandboxHome keeps every entry the wizard exposes, and the PATH it
// reports, inside home instead of the user's real home directory.
func WithSandboxHome(
	home string,
) Option {
	return func(o *options) { o.shelf = append(o.shelf, shelf.WithSandboxHome(home)) }
}

func New(
	depExec stepdeps.Executor,
	extractMaxBytes int64,
	opts ...Option,
) (Wizard, error) {
	rt, err := wizrt.New()
	if err != nil {
		return nil, err
	}

	cfg := options{}
	for _, opt := range opts {
		opt(&cfg)
	}
	sh := shelf.New(cfg.shelf...)

	shutdownCtx, cancel := context.WithCancel(context.Background())

	return &wizard{
		runner:      runner.New(rt, sh, depExec, extractMaxBytes),
		runtime:     rt,
		shelf:       sh,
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
	oneShot := IsOneShotMethod(req.Method) || opensSurface(req.Steps)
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

// opensSurface reports whether any of steps gives its run an interface.
func opensSurface(steps []domainstep.Step) bool {
	for _, s := range steps {
		if run, ok := s.(domainstep.RunStep); ok && run.UI != nil {
			return true
		}
	}
	return false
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

func (w *wizard) HasApp(
	ctx context.Context,
	workdir string,
) (bool, error) {
	_, err := w.shelf.AppEntry(ctx, workdir)
	if errors.Is(err, shelf.ErrNoApp) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("has app %s: %w", workdir, err)
	}
	return true, nil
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
