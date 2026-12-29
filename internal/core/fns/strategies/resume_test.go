package strategies

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
)

func resumable(
	content string,
	isCut bool,
) http.HandlerFunc {
	return func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("ETag", `"`+content+`"`)
		if !isCut {
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader([]byte(content)))
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		_, _ = w.Write([]byte(content[:len(content)/2]))
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}
}

func inTurn(
	t *testing.T,
	answers ...http.HandlerFunc,
) (url string, asked chan string) {
	t.Helper()
	asked = make(chan string, len(answers)+1)
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		turn := len(asked)
		asked <- r.Header.Get("Range")
		answers[turn](w, r)
	}))
	t.Cleanup(server.Close)
	return server.URL, asked
}

func TestRemote_Download_Cancelled_GoesOn(
	t *testing.T,
) {
	testCases := []struct {
		name string
		then string
	}{
		{name: "with the rest", then: "0123456789"},
		{name: "from the start when the file changed", then: "abcdefghijkl"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			url, asked := inTurn(t, resumable("0123456789", true), resumable(tc.then, false))
			dst := filepath.Join(t.TempDir(), "file")
			r := NewRemote(config.Default())
			ctx, cancel := context.WithCancel(context.Background())
			require.ErrorIs(t, r.Download(ctx, url, dst, func(int) { cancel() }), context.Canceled)
			var reported int

			err := r.Download(context.Background(), url, dst, func(written int) { reported = written })

			require.NoError(t, err)
			written, err := os.ReadFile(dst)
			require.NoError(t, err)
			assert.Equal(t, tc.then, string(written))
			assert.Equal(t, len(tc.then), reported)
			assert.Equal(t, []string{"", "bytes=5-"}, []string{<-asked, <-asked})
		})
	}
}

func TestRemote_Download_OneRequestAFile(
	t *testing.T,
) {
	for name, status := range map[string]int{"found": http.StatusOK, "refused": http.StatusNotFound} {
		t.Run(name, func(
			t *testing.T,
		) {
			url, asked := inTurn(t, func(
				w http.ResponseWriter,
				_ *http.Request,
			) {
				w.WriteHeader(status)
				_ = http.NewResponseController(w).Flush()
				_, _ = w.Write([]byte("no length named"))
			})

			err := NewRemote(config.Default()).Download(context.Background(), url, filepath.Join(t.TempDir(), "file"), nil)

			assert.Equal(t, status == http.StatusOK, err == nil)
			assert.Len(t, asked, 1)
		})
	}
}
