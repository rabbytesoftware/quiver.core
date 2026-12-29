package fns_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/mocks"
)

type heldBody struct {
	ctx   context.Context
	after time.Duration
}

func (b *heldBody) Read(
	_ []byte,
) (int, error) {
	select {
	case <-time.After(b.after):
		return 0, http.ErrBodyReadAfterClose
	case <-b.ctx.Done():
		return 0, context.Cause(b.ctx)
	}
}

func (b *heldBody) Close() error {
	return nil
}

func holding(
	after time.Duration,
) config.Option {
	return config.WithHTTPClient(mocks.NewMockHTTPClient(mocks.RoundTripFunc(func(
		req *http.Request,
	) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: &heldBody{ctx: req.Context(), after: after}}, nil
	})))
}

func TestDownload_InLine_TheTimeoutCountsItsTurnOnly(
	t *testing.T,
) {
	dir := t.TempDir()
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := fns.NewLine()
		ended := make(chan time.Duration, 2)
		start := time.Now()
		download := func(
			name string,
			lasts time.Duration,
			limit time.Duration,
		) {
			_ = fns.Download(t.Context(), "https://example.com/"+name, filepath.Join(dir, name), nil,
				holding(lasts), fns.InLine(l, name), config.WithTurnTimeout(limit))
			ended <- time.Since(start)
		}
		go download("first", time.Hour, 2*time.Hour)
		synctest.Wait()
		go download("second", 2*time.Hour, time.Minute)

		assert.Equal(t, []time.Duration{time.Hour, time.Hour + time.Minute}, []time.Duration{<-ended, <-ended})
		assertGone(t, l, "first", "second")
	})
}

func assertGone(
	t *testing.T,
	l fns.Line,
	owners ...string,
) {
	t.Helper()
	for _, owner := range owners {
		_, isInLine := l.TurnOf(owner)
		assert.False(t, isInLine, owner)
	}
}

func TestDownload_InLine_SaysWhatHasArrived(
	t *testing.T,
) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		_, _ = w.Write([]byte("0123456789"))
	}))
	t.Cleanup(server.Close)
	l := fns.NewLine()
	var turn fns.Turn

	err := fns.Download(context.Background(), server.URL, filepath.Join(t.TempDir(), "file"), func(int) {
		turn, _ = l.TurnOf("a")
	}, fns.InLine(l, "a"))

	require.NoError(t, err)
	assert.Equal(t, fns.Turn{State: "loading", Received: 10, Total: new(int64(10))}, turn)
	assertGone(t, l, "a")
}

func TestDownload_InLine_CancelledWhileWaiting_AsksNothing(
	t *testing.T,
) {
	dir := t.TempDir()
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := fns.NewLine()
		first, endFirst := context.WithCancel(t.Context())
		go func() {
			_ = fns.Download(first, "https://example.com/a", filepath.Join(dir, "a"), nil, holding(time.Hour), fns.InLine(l, "a"))
		}()
		synctest.Wait()
		second, cancel := context.WithCancel(t.Context())
		var said []int
		ended := make(chan error, 1)
		go func() {
			ended <- fns.Download(second, "https://example.com/b", filepath.Join(dir, "b"), func(received int) {
				said = append(said, received)
			}, holding(time.Hour), fns.InLine(l, "b"))
		}()
		synctest.Wait()

		cancel()

		require.ErrorIs(t, <-ended, context.Canceled)
		assert.Equal(t, []int{0}, said)
		assert.NoFileExists(t, filepath.Join(dir, "b"))
		assertGone(t, l, "b")
		endFirst()
		synctest.Wait()
		assertGone(t, l, "a")
	})
}

type controlled struct {
	line   fns.Line
	path   string
	ranges []string
	parts  chan string
	said   chan int
	left   chan struct{}
	ended  chan error
}

func startControlled(
	t *testing.T,
	limit time.Duration,
) *controlled {
	t.Helper()
	c := &controlled{
		line: fns.NewLine(), path: filepath.Join(t.TempDir(), "file"),
		parts: make(chan string), said: make(chan int, 100), ended: make(chan error, 1), left: make(chan struct{}, 9),
	}
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		c.ranges = append(c.ranges, r.Header.Get("Range"))
		w.Header().Set("ETag", `"v1"`)
		status, length := http.StatusOK, "10"
		if r.Header.Get("Range") == "bytes=5-" {
			w.Header().Set("Content-Range", "bytes 5-9/10")
			status, length = http.StatusPartialContent, "5"
		}
		w.Header().Set("Content-Length", length)
		w.WriteHeader(status)
		_ = http.NewResponseController(w).Flush()
		for {
			select {
			case part, isMore := <-c.parts:
				if !isMore {
					return
				}
				_, _ = w.Write([]byte(part))
				_ = http.NewResponseController(w).Flush()
			case <-r.Context().Done():
				c.left <- struct{}{}
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	go func() {
		c.ended <- fns.Download(context.Background(), server.URL, c.path, func(received int) { c.said <- received },
			fns.InLine(c.line, "a"), config.WithTurnTimeout(limit))
	}()
	c.parts <- "01234"
	require.Equal(t, 5, <-c.said)
	return c
}

func (c *controlled) isPaused() bool {
	turn, _ := c.line.TurnOf("a")
	return turn.State == "paused"
}

func TestDownload_InLine_PausedAndResumed_GoesOnWithTheRest(
	t *testing.T,
) {
	c := startControlled(t, time.Hour)
	require.NoError(t, c.line.Change("a", fns.Change{Paused: new(true)}))
	require.Equal(t, 5, <-c.said)
	<-c.left
	require.True(t, c.isPaused())
	held, err := os.ReadFile(c.path)
	require.NoError(t, err)

	require.NoError(t, c.line.Change("a", fns.Change{Paused: new(false)}))
	c.parts <- "56789"
	close(c.parts)

	require.NoError(t, <-c.ended)
	written, err := os.ReadFile(c.path)
	require.NoError(t, err)
	assert.Equal(t, "01234", string(held))
	assert.Equal(t, "0123456789", string(written))
	assert.Equal(t, []string{"", "bytes=5-"}, c.ranges)
}

func TestDownload_InLine_Cancelled_LeavesNothing(
	t *testing.T,
) {
	testCases := map[string][]fns.Change{
		"while it loads":     nil,
		"while it is paused": {{Paused: new(true)}},
	}
	for name, changes := range testCases {
		t.Run(name, func(
			t *testing.T,
		) {
			c := startControlled(t, time.Hour)
			for _, change := range changes {
				require.NoError(t, c.line.Change("a", change))
				require.Equal(t, 5, <-c.said)
			}

			require.NoError(t, c.line.Cancel("a"))

			require.ErrorIs(t, <-c.ended, fns.ErrCancelled)
			assert.NoFileExists(t, c.path)
			assert.NoFileExists(t, c.path+config.MarkSuffix)
			assertGone(t, c.line, "a")
		})
	}
}

func TestDownload_InLine_ThePauseIsNotCounted(
	t *testing.T,
) {
	dir := t.TempDir()
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := fns.NewLine()
		start, ended := time.Now(), make(chan time.Duration, 1)
		go func() {
			_ = fns.Download(t.Context(), "https://example.com/a", filepath.Join(dir, "a"), nil,
				holding(24*time.Hour), fns.InLine(l, "a"), config.WithTurnTimeout(10*time.Minute))
			ended <- time.Since(start)
		}()
		time.Sleep(4 * time.Minute)
		require.NoError(t, l.Change("a", fns.Change{Paused: new(true)}))
		time.Sleep(time.Hour)
		require.NoError(t, l.Change("a", fns.Change{Paused: new(false)}))

		assert.Equal(t, 70*time.Minute, <-ended)
	})
}
