package strategies_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/strategies"
)

func withoutHead(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func TestSize(
	t *testing.T,
) {
	content := contentOf('a')
	size, none := int64(contentSize), int64(0)
	testCases := []struct {
		name   string
		server http.Handler
		want   *int64
	}{
		{"answers HEAD", &fileServer{content: content}, &size},
		{"answers only a range", withoutHead(&fileServer{content: content}), &size},
		{"answers only the whole file", withoutHead(&fileServer{content: content, ignoreRange: true}), &size},
		{"gives no size", &fileServer{content: content, chunked: true}, nil},
		{"has an empty file", &fileServer{content: []byte{}}, &none},
		{"sends it compressed", encodedServer("gzip", content), nil},
		{"does not have it", http.NotFoundHandler(), nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := strategies.Size(t.Context(), config.Default(), served(t, tc.server))

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSize_NobodyAnswers(
	t *testing.T,
) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	_, err := strategies.Size(t.Context(), config.Default(), gone.URL)
	require.Error(t, err)

	_, err = strategies.Size(t.Context(), config.Default(), "http://[::1")
	require.ErrorContains(t, err, "missing ']'")
}
