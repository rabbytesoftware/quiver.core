package internal

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

func newTestContainer(t *testing.T) *Container {
	t.Helper()

	// New now wires core.NewAt into construction, which reassigns
	// slog.Default() for the process. Restore it so one test's logger never
	// leaks into the next.
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	c, err := New(context.Background(), "v0.0.0-test", "test-build", WithHomeDir(t.TempDir()))
	require.NoError(t, err)
	return c
}

func TestWithHomeDir_SetsOption(t *testing.T) {
	cfg := internalOpts{}
	WithHomeDir("/tmp/quiver-test")(&cfg)
	assert.Equal(t, "/tmp/quiver-test", cfg.homeDir)
}

func TestNew_Success_WiresEveryLayer(t *testing.T) {
	c := newTestContainer(t)
	t.Cleanup(func() { _ = c.Shutdown() })

	assert.NotNil(t, c.Engines)
	assert.NotNil(t, c.Adapters)
	assert.NotNil(t, c.App)
	assert.NotNil(t, c.API)
}

func TestNew_WithHomeDir_ScopesConfigAndLoggingToo(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	home := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, "config.yaml"), []byte(`config:
  logger:
    enabled: true
    level: info
`), 0o644))

	c, err := New(context.Background(), "v0.0.0-test", "test-build", WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Shutdown() })

	// core.NewAt reads config.yaml and initializes logging from the same
	// home this container was given — a regression here would mean it
	// silently fell back to the real process ~/.quiver instead. lumberjack
	// creates the log file lazily on first write, so force one.
	slog.Info("probe")
	_, statErr := os.Stat(filepath.Join(home, "logs", "Quiver.log"))
	assert.NoError(t, statErr, "expected Quiver.log under the container's own home, not ~/.quiver")
}

func TestNew_UnusableHome_SaysSo(
	t *testing.T,
) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	home := filepath.Join(t.TempDir(), "home")
	require.NoError(t, os.WriteFile(home, []byte("not a directory"), 0o600))

	_, err := New(context.Background(), "v0.0.0-test", "test-build", WithHomeDir(home))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "internal: home")
}

func TestContainer_ShutdownPhases_ClosesStoresAfterEveryDrain(
	t *testing.T,
) {
	c := newTestContainer(t)
	t.Cleanup(func() { _ = c.Shutdown() })

	names := make([]string, 0, 6)
	for _, p := range c.shutdownPhases() {
		names = append(names, p.Name)
	}

	assert.Equal(t,
		[]string{"api shutdown", "update commits drain", "app shutdown", "engine shutdown", "adapters close", "home release", "logger close"},
		names,
		"update commits drain under their own budget before the aggregates they write to, "+
			"stores close only after every aggregate has drained, logger last of all")
}

// A commit may re-resolve a remote and fetch a manifest: it gets a budget of
// its own rather than a share of the aggregates' drain.
func TestContainer_ShutdownPhases_UpdateCommitsHaveTheirOwnBudget(t *testing.T) {
	c := newTestContainer(t)
	t.Cleanup(func() { _ = c.Shutdown() })

	for _, p := range c.shutdownPhases() {
		if p.Name == "update commits drain" {
			assert.Equal(t, updateCommitsDrainTimeout, p.Timeout)
			assert.Greater(t, p.Timeout, appDrainTimeout)
			return
		}
	}
	t.Fatal("no update commits drain phase")
}

func TestContainer_Shutdown_DrainsAndClosesEveryLayer(t *testing.T) {
	c := newTestContainer(t)

	require.NoError(t, c.Shutdown())
}

func TestContainer_Shutdown_RunsEveryPhaseDespiteFailure(t *testing.T) {
	c := newTestContainer(t)

	require.NoError(t, c.Shutdown())

	// A second pass fails on every already-drained aggregate. Both the app and
	// the engine phase must appear: the engine phase runs only if the app
	// phase's failure did not abort the sequence.
	err := c.Shutdown()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "internal: app shutdown")
	assert.Contains(t, err.Error(), "internal: engine shutdown")
}

func TestContainer_Start_ShutdownFails_ReturnsError(t *testing.T) {
	c := newTestContainer(t)
	require.NoError(t, c.Shutdown())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := c.Start(ctx, "tcp://127.0.0.1:0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "internal: app shutdown")
}

func TestContainer_Start_ContextCancelled_ShutsDownCleanly(t *testing.T) {
	c := newTestContainer(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, c.Start(ctx, "tcp://127.0.0.1:0"))
}

func TestContainer_Start_ListenerFails_ReturnsGatewayError(t *testing.T) {
	c := newTestContainer(t)
	t.Cleanup(func() { _ = c.Shutdown() })

	err := c.Start(context.Background(), "grpc://127.0.0.1:0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "internal: gateway")
}

func TestContainer_Start_MalformedHost_ReturnsGatewayError(t *testing.T) {
	c := newTestContainer(t)
	t.Cleanup(func() { _ = c.Shutdown() })

	// Missing "://" entirely: gateway.Scheme itself rejects this, before
	// gateway.New (and thus the listener) is ever reached.
	err := c.Start(context.Background(), "not-a-uri")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "internal: gateway")
}

func TestContainer_Start_TCPHost_RequiresAuth(t *testing.T) {
	c := newTestContainer(t)
	t.Cleanup(func() { _ = c.Shutdown() })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, c.Start(ctx, "tcp://127.0.0.1:0"))
	assert.True(t, c.authGate.Required())
}

func TestContainer_Start_UnixHost_DoesNotRequireAuth(
	t *testing.T,
) {
	c := newTestContainer(t)
	t.Cleanup(func() { _ = c.Shutdown() })

	sockPath := shortSocketPath(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, c.Start(ctx, "unix://"+sockPath))
	assert.False(t, c.authGate.Required())
}

func TestWithGateway_SetsOption(
	t *testing.T,
) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	cfg := internalOpts{}
	lender := gateway.NewLender(ln)
	WithGateway(lender, "tcp")(&cfg)

	assert.Same(t, lender, cfg.listener)
	assert.Equal(t, "tcp", cfg.scheme)
}

func TestPrepareGateway_Unix_BindsAndReturnsScheme(
	t *testing.T,
) {
	sockPath := shortSocketPath(t)

	ln, scheme, err := PrepareGateway("unix://" + sockPath)
	require.NoError(t, err)
	defer ln.Close()

	assert.Equal(t, "unix", scheme)

	conn, err := net.Dial("unix", sockPath)
	require.NoError(t, err, "PrepareGateway must return a listener that is actually bound")
	conn.Close()
}

func TestPrepareGateway_TCP_BindsAndReturnsScheme(t *testing.T) {
	ln, scheme, err := PrepareGateway("tcp://127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	assert.Equal(t, "tcp", scheme)

	conn, err := net.Dial("tcp", ln.Addr().String())
	require.NoError(t, err)
	conn.Close()
}

func TestPrepareGateway_MalformedHost_ReturnsGatewayError(t *testing.T) {
	_, _, err := PrepareGateway("not-a-uri")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "internal: gateway")
}

func TestPrepareGateway_DaemonAlreadyRunning_ReturnsErrorWithoutBindingASecondListener(
	t *testing.T,
) {
	sockPath := shortSocketPath(t)

	winner, _, err := PrepareGateway("unix://" + sockPath)
	require.NoError(t, err)
	defer winner.Close()

	_, _, err = PrepareGateway("unix://" + sockPath)
	require.Error(t, err, "a second PrepareGateway for the same path must fail rather than hand back a listener nothing else can serve on")
	assert.Contains(t, err.Error(), "internal: gateway")
}

// TestNew_WithGateway_StartReusesTheProvidedListener proves the seam
// PrepareGateway exists for: once WithGateway hands New a listener, Start
// must use it as-is, never re-resolving host/config or asking gateway.New for
// a second one of its own. A host argument that would fail Start's own
// fallback resolution (bindGateway) is passed on purpose -- Start reaching
// that fallback at all would surface as this test failing instead of the
// silent double-bind the fallback exists to prevent in the first place.
func TestNew_WithGateway_StartReusesTheProvidedListener(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	ln, scheme, err := PrepareGateway("tcp://127.0.0.1:0")
	require.NoError(t, err)

	c, err := New(
		context.Background(),
		"v0.0.0-test",
		"test-build",
		WithHomeDir(t.TempDir()),
		WithGateway(ln, scheme),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Shutdown() })

	assert.True(t, c.authGate.Required(), "New must flip authGate itself for a pre-bound tcp listener, since Start will skip its own scheme resolution")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, c.Start(ctx, "not-a-uri"), "Start must reuse the pre-bound listener rather than resolving host at all")
}

func TestWithChannel_SetsOption(t *testing.T) {
	cfg := internalOpts{}
	WithChannel("nightly-latest")(&cfg)
	assert.Equal(t, "nightly-latest", cfg.channel)
}

func TestWithRecommendations_SetsOption(t *testing.T) {
	cfg := internalOpts{}

	WithRecommendations()(&cfg)

	assert.True(t, cfg.recommendations)
}

func TestNew_WithoutRecommendations_DoesNotLaunchTheRefreshLoop(t *testing.T) {
	c := newTestContainer(t)
	t.Cleanup(func() { _ = c.Shutdown() })

	assert.False(t, c.recommendations, "a container built without the option never reaches a git host")
}

// The context is already cancelled, so the loop the option launches stops before
// it can search anything: this covers the wiring without a network call.
func TestContainer_Start_WithRecommendations_LaunchesTheLoopAndShutsDownCleanly(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	c, err := New(context.Background(), "v0.0.0-test", "test-build", WithHomeDir(t.TempDir()), WithRecommendations())
	require.NoError(t, err)
	require.True(t, c.recommendations)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, c.Start(ctx, "tcp://127.0.0.1:0"))
}

func TestNew_Versions_ReportsTheBuildStampsAndTheConsoleFeature(
	t *testing.T,
) {
	prev := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(prev)
	})
	c, err := New(
		context.Background(), "v0.0.0-test", "7", WithHomeDir(t.TempDir()),
		WithCommit("abc123"), WithBuiltAt("2026-10-04T13:47:00Z"), WithChannel("nightly-latest"),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = c.Shutdown()
	})

	rec := httptest.NewRecorder()
	c.API.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/versions", nil))

	assert.Contains(t, rec.Body.String(), `"commit":"abc123","built_at":"2026-10-04T13:47:00Z","channel":"nightly-latest","features":["console.v1"]`)
}

func TestNew_ConsoleLogs_ServeTheDaemonsOwnRecords(
	t *testing.T,
) {
	c := newTestContainer(t)
	t.Cleanup(func() {
		_ = c.Shutdown()
	})
	slog.Info("console ring probe", "component", "internal-test")
	served := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		defer close(served)
		c.API.ServeHTTP(w, r)
	}))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v0/console/logs"
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	defer func() {
		_ = conn.Close()
		<-served
	}()

	var frame map[string]any
	for frame == nil || frame["msg"] != "console ring probe" {
		require.NoError(t, conn.ReadJSON(&frame))
		require.NotEqual(t, "ready", frame["type"], "the probe must be replayed before ready")
	}
	assert.Equal(t, "internal-test", frame["component"])
}

func shortSocketPath(
	t *testing.T,
) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "qv-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	return filepath.Join(dir, "s")
}

const (
	preparing = `{"status":"starting","reason":"its data is being prepared","started_by":"0f8b"}`
	leave     = "POST /v0/system/shutdown HTTP/1.1\r\nHost: quiver\r\nContent-Length: 0\r\n\r\n"
)

type started struct {
	folder  string
	dial    func(ctx context.Context) (net.Conn, error)
	asked   <-chan struct{}
	stop    func()
	release func()
	ended   chan error
}

func startOn(
	t *testing.T,
	host string,
	folder string,
) *started {
	t.Helper()
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	lender, scheme, err := PrepareGateway(host)
	require.NoError(t, err)
	t.Cleanup(func() { _ = lender.Close() })
	ctx, stop := context.WithCancel(t.Context())
	s := &started{folder: folder, asked: ctx.Done(), stop: stop, ended: make(chan error, 1)}
	s.dial = func(ctx context.Context) (net.Conn, error) {
		if scheme == remote {
			return (&net.Dialer{}).DialContext(ctx, "tcp", lender.Addr().String())
		}
		return gateway.Dial(ctx, lender.Addr().String())
	}
	over := make(chan struct{})
	t.Cleanup(func() {
		stop()
		<-over
	})
	go func() {
		defer close(over)
		c, err := New(ctx, "v0.0.0-test", "test-build", WithHomeDir(folder), WithStop(stop), WithStartedBy("0f8b"), WithGateway(lender, scheme))
		if err == nil {
			err = c.Start(ctx, host)
		}
		s.ended <- err
	}()
	return s
}

func startHeldUp(
	t *testing.T,
) *started {
	t.Helper()
	folder := t.TempDir()
	release := holdData(t, folder)
	s := startOn(t, localHost(t), folder)
	s.release = release
	return s
}

func localHost(
	t *testing.T,
) string {
	t.Helper()
	folder, err := os.MkdirTemp("", "qi")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	return "unix://" + filepath.Join(folder, "q.sock")
}

func openData(
	t *testing.T,
	folder string,
) *gorm.DB {
	t.Helper()
	events, err := paths.EventsAt(folder)
	require.NoError(t, err)
	db, err := gorm.Open(sqlite.Open(filepath.Join(events, "arrow.db")), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	return db
}

func holdData(
	t *testing.T,
	folder string,
) func() {
	t.Helper()
	db := openData(t, folder)
	require.NoError(t, db.Exec("BEGIN EXCLUSIVE").Error)
	return func() { require.NoError(t, db.Exec("ROLLBACK").Error) }
}

func (s *started) ask(
	t *testing.T,
	method string,
	path string,
) (int, string) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return s.dial(ctx) },
	}}
	request, err := http.NewRequestWithContext(t.Context(), method, "http://quiver"+path, nil)
	require.NoError(t, err)
	response, err := client.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, string(body)
}

func (s *started) untilHeld(
	t *testing.T,
) (int, string) {
	t.Helper()
	for {
		status, body := s.ask(t, http.MethodGet, "/v0/health")
		if strings.Contains(body, homeIsHeld) {
			return status, body
		}
	}
}

func (s *started) untilReady(
	t *testing.T,
) string {
	t.Helper()
	for {
		status, body := s.ask(t, http.MethodGet, "/v0/health")
		if status == http.StatusOK {
			return body
		}
	}
}

func (s *started) untilPreparing(
	t *testing.T,
) {
	t.Helper()
	events, err := paths.EventsAt(s.folder)
	require.NoError(t, err)
	for {
		_, _ = s.ask(t, http.MethodGet, "/v0/health")
		if _, err := os.Stat(filepath.Join(events, "netbridge.db")); err == nil {
			return
		}
	}
}

func (s *started) hasTable(
	t *testing.T,
	name string,
) bool {
	t.Helper()
	return openData(t, s.folder).Migrator().HasTable(name)
}

func TestStart_TheDataIsBeingPrepared_SaysSoUntilItServes(
	t *testing.T,
) {
	s := startHeldUp(t)

	status, body := s.ask(t, http.MethodGet, "/v0/health")
	refused, sentence := s.ask(t, http.MethodGet, "/v0/runtime")
	s.release()

	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.JSONEq(t, preparing, body)
	assert.Equal(t, http.StatusServiceUnavailable, refused)
	assert.Contains(t, sentence, "Core is starting: its data is being prepared")
	assert.JSONEq(t, `{"status":"ok","started_by":"0f8b"}`, s.untilReady(t))
	asked, _ := s.ask(t, http.MethodPost, "/v0/system/shutdown")
	assert.Equal(t, http.StatusOK, asked)
	assert.NoError(t, <-s.ended)
}

func TestStart_AskedToStopWhilePreparing_FinishesThatAndLeaves(
	t *testing.T,
) {
	s := startHeldUp(t)
	s.untilPreparing(t)

	status, body := s.ask(t, http.MethodPost, "/v0/system/shutdown")
	still, _ := s.ask(t, http.MethodGet, "/v0/health")
	s.release()

	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"started_by":"0f8b"`)
	assert.Equal(t, http.StatusServiceUnavailable, still, "it goes on until its data is safe")
	require.NoError(t, <-s.ended)
	assert.True(t, s.hasTable(t, "events"))
}

func TestStart_TheSenderHangsUpAtOnce_IsStoppedAllTheSame(
	t *testing.T,
) {
	s := startHeldUp(t)
	s.untilPreparing(t)

	conn, err := s.dial(t.Context())
	require.NoError(t, err)
	_, err = io.WriteString(conn, leave)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	<-s.asked
	s.release()

	require.NoError(t, <-s.ended)
	assert.True(t, s.hasTable(t, "events"))
}

func TestNew_AskedToStopBeforeItsDataIsTouched_LeavesItAlone(
	t *testing.T,
) {
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	folder := t.TempDir()
	over, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := New(over, "v0.0.0-test", "test-build", WithHomeDir(folder))

	require.ErrorIs(t, err, context.Canceled)
	events, err := paths.EventsAt(folder)
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(events, "arrow.db"))
}

func TestStart_OverTheNetwork_WhoStartedItIsNotSaid(
	t *testing.T,
) {
	folder := t.TempDir()
	release := holdData(t, folder)
	s := startOn(t, "tcp://127.0.0.1:0", folder)

	_, starting := s.ask(t, http.MethodGet, "/v0/health")
	release()
	ready := s.untilReady(t)

	assert.JSONEq(t, `{"status":"starting","reason":"its data is being prepared"}`, starting)
	assert.JSONEq(t, `{"status":"ok"}`, ready)
}

func TestNew_SecondCoreInTheSameFolder_WaitsForTheFirstOne(
	t *testing.T,
) {
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	folder := t.TempDir()
	first, err := New(t.Context(), "v0.0.0-test", "test-build", WithHomeDir(folder))
	require.NoError(t, err)
	over, cancel := context.WithCancel(t.Context())
	cancel()

	_, refused := New(over, "v0.0.0-test", "test-build", WithHomeDir(folder))
	require.NoError(t, first.Shutdown())
	second, err := New(t.Context(), "v0.0.0-test", "test-build", WithHomeDir(folder))

	require.NoError(t, err)
	require.NoError(t, second.Shutdown())
	require.ErrorIs(t, refused, ErrHomeInUse)
	assert.ErrorContains(t, refused, folder)
}

func holdFolder(
	t *testing.T,
) string {
	t.Helper()
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	folder := t.TempDir()
	store, err := paths.StoreAt(folder)
	require.NoError(t, err)
	held, err := filelock.TryHold(filepath.Join(store, paths.HomeLock))
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })
	return folder
}

func TestNew_WaitingForItsHome_SaysThatItIsStarting(
	t *testing.T,
) {
	s := startOn(t, "tcp://127.0.0.1:0", holdFolder(t))

	status, body := s.untilHeld(t)
	other, sentence := s.ask(t, http.MethodGet, "/v0/runtime")
	refused, _ := s.ask(t, http.MethodPost, "/v0/system/shutdown")

	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.JSONEq(t, `{"status":"starting","reason":"another Core still uses this folder"}`, body)
	assert.Equal(t, http.StatusServiceUnavailable, other)
	assert.Contains(t, sentence, "Core is starting: another Core still uses this folder")
	assert.Equal(t, http.StatusServiceUnavailable, refused, "nobody is paired yet, so nobody ends it over the network")
	s.stop()
	assert.ErrorIs(t, <-s.ended, ErrHomeInUse)
}

func TestNew_WaitingForItsHome_IsEndedByAShutdown(
	t *testing.T,
) {
	s := startOn(t, localHost(t), holdFolder(t))

	_, _ = s.untilHeld(t)
	status, body := s.ask(t, http.MethodPost, "/v0/system/shutdown")

	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"pid":`+strconv.Itoa(os.Getpid()))
	assert.Contains(t, body, `"started_by":"0f8b"`)
	assert.ErrorIs(t, <-s.ended, ErrHomeInUse)
}
