package strategies

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/mocks"
)

type slowBody struct {
	ctx    context.Context
	pauses []time.Duration
}

func (b *slowBody) Read(
	buf []byte,
) (int, error) {
	if len(b.pauses) == 0 {
		return 0, io.EOF
	}
	pause := time.NewTimer(b.pauses[0])
	defer pause.Stop()
	select {
	case <-pause.C:
		b.pauses = b.pauses[1:]
		return copy(buf, "x"), nil
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	}
}

func (b *slowBody) Close() error {
	return nil
}

func sending(
	pauses []time.Duration,
) config.Config {
	cfg := config.Default()
	cfg.HTTPClient.Transport = mocks.RoundTripFunc(func(
		req *http.Request,
	) (*http.Response, error) {
		body := &slowBody{ctx: req.Context(), pauses: pauses}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, ContentLength: -1, Body: body}, nil
	})
	return cfg
}

func every(
	pause time.Duration,
	times int,
) []time.Duration {
	pauses := make([]time.Duration, times)
	for i := range pauses {
		pauses[i] = pause
	}
	return pauses
}

func TestRemote_Download_EndsWithTheServersSilenceOnly(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		pauses  []time.Duration
		took    time.Duration
		wantErr string
	}{
		{name: "a long one that keeps coming", pauses: every(29*time.Second, 100), took: 2900 * time.Second},
		{name: "a server that goes silent", pauses: []time.Duration{time.Second, time.Hour}, took: 31 * time.Second, wantErr: "the server was silent for 30s"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			dst := filepath.Join(t.TempDir(), "big")
			synctest.Test(t, func(
				t *testing.T,
			) {
				start := time.Now()

				err := NewRemote(sending(tc.pauses)).Download(t.Context(), "https://example.com/big", dst, nil)

				assert.Equal(t, tc.took, time.Since(start))
				if tc.wantErr != "" {
					require.ErrorContains(t, err, tc.wantErr)
					return
				}
				require.NoError(t, err)
				written, err := os.ReadFile(dst)
				require.NoError(t, err)
				assert.Len(t, written, len(tc.pauses))
			})
		})
	}
}

func TestRemote_Download_AServerThatNeverAnswers(
	t *testing.T,
) {
	dst := filepath.Join(t.TempDir(), "big")
	synctest.Test(t, func(
		t *testing.T,
	) {
		cfg := config.Default()
		cfg.HTTPClient.Transport = mocks.RoundTripFunc(func(
			req *http.Request,
		) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		})

		err := NewRemote(cfg).Download(t.Context(), "https://example.com/big", dst, nil)

		require.ErrorContains(t, err, "the server was silent for 30s")
		assert.NoFileExists(t, dst)
	})
}

func TestRemote_Download_WithoutAClientTimeout_TheCallersDeadlineCounts(
	t *testing.T,
) {
	dst := filepath.Join(t.TempDir(), "big")
	synctest.Test(t, func(
		t *testing.T,
	) {
		cfg := sending(every(time.Hour, 100))
		config.WithTimeout(0)(&cfg)
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Minute)
		defer cancel()
		start := time.Now()

		err := NewRemote(cfg).Download(ctx, "https://example.com/big", dst, nil)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 90*time.Minute, time.Since(start))
	})
}
