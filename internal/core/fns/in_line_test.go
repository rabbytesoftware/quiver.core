package fns_test

import (
	"context"
	"net/http"
	"net/http/httptest"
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
		assert.Empty(t, l.Turns())
	})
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
	var turns []fns.Turn

	err := fns.Download(context.Background(), server.URL, filepath.Join(t.TempDir(), "file"), func(int) {
		turns = l.Turns()
	}, fns.InLine(l, "a"))

	require.NoError(t, err)
	assert.Equal(t, []fns.Turn{{Owner: "a", State: "loading", Received: 10, Total: new(int64(10))}}, turns)
	assert.Empty(t, l.Turns())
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
		assert.Len(t, l.Turns(), 1)
		endFirst()
		synctest.Wait()
		assert.Empty(t, l.Turns())
	})
}
