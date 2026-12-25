package internal

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

const (
	preparing = `{"status":"starting","reason":"its data is being prepared","started_by":"0f8b"}`
	leave     = "POST /v0/system/shutdown HTTP/1.1\r\nHost: quiver\r\nContent-Length: 0\r\n\r\n"
)

type started struct {
	folder  string
	dial    func(ctx context.Context) (net.Conn, error)
	asked   <-chan struct{}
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
	s := &started{folder: folder, asked: ctx.Done(), ended: make(chan error, 1)}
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
