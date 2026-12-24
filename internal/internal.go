package internal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/adapter"
	"github.com/rabbytesoftware/quiver.core/internal/api"
	"github.com/rabbytesoftware/quiver.core/internal/api/middleware"
	apiv0 "github.com/rabbytesoftware/quiver.core/internal/api/v0"
	"github.com/rabbytesoftware/quiver.core/internal/app"
	"github.com/rabbytesoftware/quiver.core/internal/core"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/engine"
)

// Per-phase shutdown budgets. Each phase gets its own rather than sharing one:
// with a single budget, one slow in-flight HTTP request consumes all of it and
// the aggregate drain then runs on an already-dead context, returning
// immediately without persisting anything.
const (
	apiDrainTimeout           = 2 * time.Second
	updateCommitsDrainTimeout = 30 * time.Second
	appDrainTimeout           = 10 * time.Second
	engineDrainTimeout        = 5 * time.Second
	adapterCloseTimeout       = 5 * time.Second
	homeReleaseTimeout        = 2 * time.Second
	loggerCloseTimeout        = 2 * time.Second
)

const remote = "tcp"

type Container struct {
	Engines  *engine.Container
	Adapters *adapter.Container
	App      *app.Container
	API      *api.Container

	// authGate is the same instance the v0 router already built its
	// device-pairing middleware around. Start flips it once the listener
	// scheme is known — see middleware.AuthGate's doc comment for why that
	// reaches routes built before the flip.
	authGate *middleware.AuthGate

	listener *gateway.Lender

	// recommendations is set only via WithRecommendations: Start then launches
	// the home refresh loop, which searches real git hosts. It is opt-in so a
	// container built for a test or a command never reaches one on its own.
	recommendations bool

	// loggerShutdown closes core.New/NewAt's log file handle. Closed last,
	// after every other phase, so logging from their own shutdown still
	// reaches the file.
	loggerShutdown func() error

	home io.Closer

	notice *notice
}

// Shutdown stops accepting requests, drains every aggregate, then releases the
// storage handles.
func (c *Container) Shutdown() error {
	return shutdown.Sequence("internal", c.shutdownPhases())
}

func (c *Container) shutdownPhases() []shutdown.Phase {
	return []shutdown.Phase{
		{Name: "api shutdown", Timeout: apiDrainTimeout, Run: c.API.Shutdown},
		{Name: "update commits drain", Timeout: updateCommitsDrainTimeout, Run: c.App.DrainUpdates},
		{Name: "app shutdown", Timeout: appDrainTimeout, Run: c.App.Shutdown},
		{Name: "engine shutdown", Timeout: engineDrainTimeout, Run: c.Engines.Shutdown},
		{Name: "adapters close", Timeout: adapterCloseTimeout, Run: c.closeAdapters},
		{Name: "home release", Timeout: homeReleaseTimeout, Run: c.releaseHome},
		{Name: "logger close", Timeout: loggerCloseTimeout, Run: c.closeLogger},
	}
}

func (c *Container) releaseHome(
	_ context.Context,
) error {
	return c.home.Close()
}

func (c *Container) closeAdapters(_ context.Context) error {
	return c.Adapters.Close()
}

// closeLogger releases core.New/NewAt's log file handle. Without this, a
// process that constructs more than one Container in its lifetime — every
// test that builds one — leaks a held-open file each time; Windows refuses
// to let a later RemoveAll (e.g. t.TempDir's cleanup) delete a directory
// containing one.
func (c *Container) closeLogger(_ context.Context) error {
	if c.loggerShutdown == nil {
		return nil
	}
	return c.loggerShutdown()
}

func PrepareGateway(
	host string,
) (*gateway.Lender, string, error) {
	cfg := config.GetAPI()
	if host != "" {
		cfg.Host = host
	}

	scheme, _, err := gateway.Scheme(cfg.Host)
	if err != nil {
		return nil, "", fmt.Errorf("internal: gateway: %w", err)
	}

	listener, err := gateway.New(cfg)
	if err != nil {
		return nil, "", fmt.Errorf("internal: gateway: %w", err)
	}

	return gateway.NewLender(listener), scheme, nil
}

func (c *Container) Start(
	ctx context.Context,
	host string,
) error {
	listener, err := c.gatewayFor(host)
	if err != nil {
		return err
	}

	if ctx.Err() == nil {
		c.begin(ctx)
	}
	c.notice.end(ctx)

	runErr := make(chan error, 1)
	go func() { runErr <- c.API.Run(listener) }()

	<-ctx.Done()

	var errs []error

	if err := c.Shutdown(); err != nil {
		errs = append(errs, err)
	}

	if err := <-runErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		errs = append(errs, fmt.Errorf("internal: api: %w", err))
	}

	return errors.Join(errs...)
}

func (c *Container) begin(
	ctx context.Context,
) {
	c.Engines.Start(ctx)
	c.App.Start(ctx)
	if c.recommendations {
		c.App.StartRecommendation(ctx)
	}
}

func (c *Container) gatewayFor(
	host string,
) (net.Listener, error) {
	if c.listener != nil {
		return c.listener, nil
	}
	return c.bindGateway(host)
}

// bindGateway is Start's fallback for a Container that was never given a
// pre-bound listener via WithGateway -- every caller before PrepareGateway
// existed, and every test. It resolves and binds exactly as Start always did
// before WithGateway was added.
func (c *Container) bindGateway(host string) (net.Listener, error) {
	cfg := config.GetAPI()
	if host != "" {
		cfg.Host = host
	}

	scheme, _, err := gateway.Scheme(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("internal: gateway: %w", err)
	}
	c.authGate.SetRequired(scheme == remote)

	listener, err := gateway.New(cfg)
	if err != nil {
		return nil, fmt.Errorf("internal: gateway: %w", err)
	}

	return listener, nil
}

type internalOpts struct {
	homeDir         string
	commit          string
	builtAt         string
	channel         string
	stop            func()
	startedBy       string
	listener        *gateway.Lender
	scheme          string
	recommendations bool
}

// Option configures internal.New.
type Option func(*internalOpts)

// WithHomeDir overrides the home directory used for path resolution,
// bypassing the process-level HOME env var. The directory is threaded through
// to the engine, adapter, and app containers, which each resolve their own
// paths beneath it. An empty dir is the same as passing no option at all:
// every layer falls back to the process home.
func WithHomeDir(dir string) Option {
	return func(o *internalOpts) { o.homeDir = dir }
}

// WithCommit sets the full hash of the commit the running build came from,
// which quiver.core records against its own catalog row so a rolling release
// tag can be told apart from the build already installed.
func WithCommit(commit string) Option {
	return func(o *internalOpts) { o.commit = commit }
}

// WithBuiltAt sets the RFC 3339 UTC time the running build was compiled, which
// GET /versions reports.
func WithBuiltAt(
	builtAt string,
) Option {
	return func(
		o *internalOpts,
	) {
		o.builtAt = builtAt
	}
}

// WithChannel sets the release channel the running build was published under,
// which quiver.core registers its own catalog row as tracking.
func WithChannel(channel string) Option {
	return func(o *internalOpts) { o.channel = channel }
}

// WithStop hands the container the daemon's own cancellation, which
// POST /v0/system/shutdown triggers so the daemon leaves through the same
// graceful sequence a SIGTERM would.
func WithStop(stop func()) Option {
	return func(o *internalOpts) { o.stop = stop }
}

func WithStartedBy(
	id string,
) Option {
	return func(
		o *internalOpts,
	) {
		o.startedBy = id
	}
}

func WithGateway(
	listener *gateway.Lender,
	scheme string,
) Option {
	return func(
		o *internalOpts,
	) {
		o.listener = listener
		o.scheme = scheme
	}
}

// WithRecommendations makes Start launch the home refresh loop: it fills the
// recommended shelves in the background, which means searching the configured
// git hosts. The daemon passes it; nothing else should.
func WithRecommendations() Option {
	return func(o *internalOpts) { o.recommendations = true }
}

func New(
	ctx context.Context,
	version string,
	buildID string,
	opts ...Option,
) (*Container, error) {
	cfg := internalOpts{}
	for _, o := range opts {
		o(&cfg)
	}
	if cfg.listener == nil || cfg.scheme == remote {
		cfg.startedBy = ""
	}
	notice := giveNotice(cfg)
	container, err := build(ctx, version, buildID, cfg, notice)
	if err != nil {
		notice.end(ctx)
		return nil, err
	}
	return container, nil
}

func build(
	ctx context.Context,
	version string,
	buildID string,
	cfg internalOpts,
	notice *notice,
) (*Container, error) {
	var processCore *core.Core
	var loggerShutdown func() error
	if cfg.homeDir != "" {
		processCore, loggerShutdown = core.NewAt(cfg.homeDir)
	} else {
		processCore, loggerShutdown = core.New()
	}

	home, err := holdHome(ctx, cfg, notice)
	if err != nil {
		_ = loggerShutdown()
		return nil, err
	}
	release := func() {
		shutdown.CloseAll(home)
		_ = loggerShutdown()
	}

	if err := ctx.Err(); err != nil {
		release()
		return nil, fmt.Errorf("internal: %w", err)
	}

	engines, err := engine.New(context.WithoutCancel(ctx), engine.WithHomeDir(cfg.homeDir))
	if err != nil {
		release()
		return nil, fmt.Errorf("internal: engine: %w", err)
	}

	adapters, err := adapter.New(adapter.WithHomeDir(cfg.homeDir))
	if err != nil {
		release()
		return nil, fmt.Errorf("internal: adapter: %w", err)
	}

	appContainer, err := app.New(
		engines,
		adapters,
		app.WithHomeDir(cfg.homeDir),
		app.WithVersion(version),
		app.WithCommit(cfg.commit),
		app.WithChannel(cfg.channel),
		app.WithStop(cfg.stop),
		app.WithStartedBy(cfg.startedBy),
	)
	if err != nil {
		release()
		return nil, fmt.Errorf("internal: app: %w", err)
	}

	v0Container, err := apiv0.New(appContainer)
	if err != nil {
		release()
		return nil, fmt.Errorf("internal: api/v0: %w", err)
	}
	v0Container.ConsoleLogs = processCore.Logs()
	v0Container.ConsoleVersion = version
	v0Container.StartedBy = cfg.startedBy

	apiContainer, err := api.New(appContainer.Hub, api.BuildInfo{
		Version:  version,
		BuildID:  buildID,
		Commit:   cfg.commit,
		BuiltAt:  cfg.builtAt,
		Channel:  cfg.channel,
		Features: []string{"console.v1"},
	}, v0Container)
	if err != nil {
		release()
		return nil, fmt.Errorf("internal: api: %w", err)
	}
	if cfg.listener != nil {
		v0Container.AuthGate.SetRequired(cfg.scheme == remote)
	}

	return &Container{
		Engines:         engines,
		Adapters:        adapters,
		App:             appContainer,
		API:             apiContainer,
		authGate:        v0Container.AuthGate,
		listener:        cfg.listener,
		recommendations: cfg.recommendations,
		loggerShutdown:  loggerShutdown,
		home:            home,
		notice:          notice,
	}, nil
}
