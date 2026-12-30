package wizard

import (
	"context"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/appwatch"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/probe"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	stepdeps "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/dependencies"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
	stepexpose "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/expose"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/sequence"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/supervision"
)

const NewestOutput = models.NewestOutput

// maxProbeDuration bounds every Probe call regardless of what its steps'
// manifest declares, or fails to declare. A probe runs synchronously on
// Add's own request goroutine (POST /v0/arrow/:ns), not on a supervised,
// cancellable-on-shutdown execution the way _install/_update do — so an
// undeclared or generous per-step timeout would otherwise block that
// endpoint for as long as the manifest's steps take, one manifest author's
// mistake away from indefinitely. A preinstalled check is meant to be a
// quick detect-or-not; this ceiling makes that true even if a future
// validator gap or a bypassed one lets an unbounded step through.
const maxProbeDuration = 30 * time.Second

// Re-exports from internal/models — public API of the wizard package.
type (
	Event       = models.Event
	EventKind   = models.EventKind
	Execution   = models.Execution
	RunRequest  = models.RunRequest
	OutputQuery = models.OutputQuery
	PathStatus  = shelf.PathStatus
	Library     = appwatch.Library
	Program     = wizrt.Identity
)

const (
	EventKindStepStarted   = models.EventKindStepStarted
	EventKindStepCompleted = models.EventKindStepCompleted
	EventKindStepFailed    = models.EventKindStepFailed
	EventKindStepProgress  = models.EventKindStepProgress
	EventKindPID           = models.EventKindPID
	EventKindEnded         = models.EventKindEnded
	EventKindStillRunning  = models.EventKindStillRunning
	EventKindDetached      = models.EventKindDetached
	EventKindSurface       = models.EventKindSurface
	EventKindSurfaceClosed = models.EventKindSurfaceClosed
)

var (
	ErrUnknownStepType = models.ErrUnknownStepType
	ErrShuttingDown    = models.ErrShuttingDown
	ErrVacuousProbe    = models.ErrVacuousProbe
	ErrNoOutput        = models.ErrNoOutput

	// ErrChecksumMismatch is what a failed fetch step's event carries when the
	// downloaded content did not match the checksum its manifest declares.
	ErrChecksumMismatch = stepdownload.ErrChecksumMismatch
)

type Wizard interface {
	appwatch.Looks
	Downloads() fns.LineControl

	// Start executes req.Steps in a background goroutine and returns immediately.
	// Events are delivered on the returned Execution; the goroutine exits when all
	// steps finish or ctx is cancelled.
	Start(
		ctx context.Context,
		req RunRequest,
	) Execution

	Resume(
		ctx context.Context,
		req RunRequest,
	) Execution

	EndProgram(
		ctx context.Context,
		ns domain.Namespace,
		pid int,
		startedAt string,
	) error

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

	ReadOutput(
		ctx context.Context,
		query OutputQuery,
	) (domainRuntime.Output, error)
	MoveOutput(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	)
	DropOutput(
		ctx context.Context,
		ns domain.Namespace,
	)
	PlaceEntries(
		ctx context.Context,
		arrow *domain.Arrow,
		workDir string,
	)
	MovedApps(
		ctx context.Context,
		workDir string,
	) ([]string, error)

	PathStatus(
		ctx context.Context,
	) (PathStatus, error)
	SetupPath(
		ctx context.Context,
	) (PathStatus, error)
}

type wizard struct {
	appwatch.AppWatch
	sequence     sequence.Sequence
	supervision  supervision.Supervision
	shelf        shelf.Shelf
	exposer      stepexpose.Handler
	output       output.Output
	downloads    fns.Line
	shutdownCtx  context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup // tracks one-shot executions and probes; see IsOneShotMethod
	shutdownOnce sync.Once
	done         chan struct{}
	mu           sync.Mutex
	shutting     bool
}

type options struct {
	shelf []shelf.Option
	logs  func() (string, error)
}

type Option func(*options)

// WithSandboxHome keeps every entry the wizard exposes, and the PATH it
// reports, inside home instead of the user's real home directory.
func WithSandboxHome(
	home string,
) Option {
	return func(o *options) {
		o.shelf = append(o.shelf, shelf.WithSandboxHome(home))
		o.logs = func() (string, error) { return paths.LogsAt(home) }
	}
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

	cfg := options{logs: paths.Logs}
	for _, opt := range opts {
		opt(&cfg)
	}
	sh := shelf.New(cfg.shelf...)

	shutdownCtx, cancel := context.WithCancel(context.Background()) // #nosec G118 -- cancel is stored in w.cancel and called in Shutdown

	exposer := stepexpose.NewHandler(sh)
	downloads := fns.NewLine()
	w := &wizard{
		supervision: supervision.New(rt),
		AppWatch:    appwatch.New(sh.OwnApp, rt.OpenedFrom),
		shelf:       sh,
		sequence:    sequence.New(rt, sh, exposer, downloads, depExec, extractMaxBytes),
		exposer:     exposer,
		output:      output.New(cfg.logs),
		downloads:   downloads,
		shutdownCtx: shutdownCtx,
		cancel:      cancel,
		done:        make(chan struct{}),
	}

	return w, nil
}

func (w *wizard) Start(
	ctx context.Context,
	req RunRequest,
) Execution {
	w.mu.Lock()
	if w.shutting {
		w.mu.Unlock()
		exec := models.NewExecution()
		exec.Finish(domainRuntime.ExecutionOutcomeCancelled)
		return exec
	}
	exec := w.supervision.Begin(req)
	oneShot := IsOneShotMethod(req.Method) || opensSurface(req.Steps) || req.Beside != ""
	if oneShot {
		w.wg.Add(1)
	}
	req.OutputPath = w.output.Begin(context.WithoutCancel(ctx), req, exec.Done())
	go func() {
		if oneShot {
			defer w.wg.Done()
		}

		runCtx, runCancel := context.WithCancel(ctx)
		defer runCancel()

		if oneShot {
			stop := context.AfterFunc(w.shutdownCtx, runCancel)
			defer stop()
		}

		outcome := w.supervision.Run(runCtx, req, exec, w.sequence.Run)
		exec.Finish(outcome)
	}()
	w.mu.Unlock()

	return exec
}

func (w *wizard) Probe(
	ctx context.Context,
	req RunRequest,
) error {
	if err := probe.Check(req); err != nil {
		return err
	}

	if err := w.enterProbe(); err != nil {
		return err
	}
	defer w.wg.Done()

	runCtx, cancel := context.WithTimeout(ctx, maxProbeDuration)
	defer cancel()
	stop := context.AfterFunc(w.shutdownCtx, cancel)
	defer stop()

	return probe.Run(runCtx, req, w.sequence.Step)
}

// enterProbe claims a slot in the shutdown wait group, or refuses when the
// wizard is already shutting down. The caller owns w.wg.Done on success.
func (w *wizard) enterProbe() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.shutting {
		return ErrShuttingDown
	}
	w.wg.Add(1)

	return nil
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

func (w *wizard) Downloads() fns.LineControl {
	return w.downloads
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

	if err := w.StopWatching(ctx); err != nil {
		return err
	}

	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *wizard) Resume(
	ctx context.Context,
	req RunRequest,
) Execution {
	exec := w.supervision.Resume(ctx, req, opensSurface)
	if len(req.Steps) > 0 {
		w.output.TakeUp(context.WithoutCancel(ctx), req, exec.Done())
	}
	return exec
}

func (w *wizard) ReadOutput(
	ctx context.Context,
	query OutputQuery,
) (domainRuntime.Output, error) {
	return w.output.Read(ctx, query)
}

func (w *wizard) MoveOutput(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) {
	w.output.Move(ctx, from, to)
}

func (w *wizard) DropOutput(
	ctx context.Context,
	ns domain.Namespace,
) {
	w.output.Drop(ctx, ns)
}

func (w *wizard) EndProgram(
	ctx context.Context,
	ns domain.Namespace,
	pid int,
	startedAt string,
) error {
	return w.supervision.EndProgram(ctx, RunRequest{Namespace: ns, PID: pid, StartedAt: startedAt})
}

func (w *wizard) PlaceEntries(
	ctx context.Context,
	arrow *domain.Arrow,
	workDir string,
) {
	w.exposer.Place(ctx, arrow, workDir)
}

func (w *wizard) MovedApps(
	ctx context.Context,
	workDir string,
) ([]string, error) {
	return w.shelf.MovedApps(ctx, workDir)
}
