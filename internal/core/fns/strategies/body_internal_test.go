package strategies

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodingOf(
	t *testing.T,
) {
	testCases := []struct {
		sent string
		want string
	}{
		{"", ""},
		{"identity", ""},
		{" GZIP ", "gzip"},
		{"br", "br"},
	}
	for _, tc := range testCases {
		t.Run(tc.sent, func(t *testing.T) {
			assert.Equal(t, tc.want, encodingOf(http.Header{"Content-Encoding": {tc.sent}}))
		})
	}
}

func TestDecoded_SomethingThatIsNotWhatItSays(
	t *testing.T,
) {
	resp := &http.Response{
		Header: http.Header{"Content-Encoding": {"gzip"}},
		Body:   io.NopCloser(strings.NewReader("not compressed at all")),
	}

	_, err := decoded(resp)

	require.ErrorContains(t, err, "invalid header")
}
