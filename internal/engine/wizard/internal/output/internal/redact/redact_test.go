package redact_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/redact"
)

func TestPieces(
	t *testing.T,
) {
	pieces := redact.Pieces([]string{"pass", "", "123", "BEGIN\nabcdefgh\r\nEND", "pass"})

	assert.Equal(t, []string{"abcdefgh", "BEGIN", "pass"}, pieces)
	assert.Empty(t, redact.Pieces(nil))
}

func TestPast(
	t *testing.T,
) {
	pieces := redact.Pieces([]string{"password", "pass"})

	assert.Equal(t, int64(8), redact.Margin(pieces))
	assert.Zero(t, redact.Margin(nil))
	assert.Equal(t, 1, redact.Past([]byte("a password b"), 1, pieces))
	assert.Equal(t, 10, redact.Past([]byte("a password b"), 6, pieces))
	assert.Equal(t, 1, redact.Past([]byte("a"), 6, pieces))
}

func TestBetween(
	t *testing.T,
) {
	testCases := []struct {
		name string
		text string
		from int
		want string
		cut  int
	}{
		{name: "nothing secret", text: "plain", want: "plain"},
		{name: "every place", text: "pass and pass", want: "[redacted] and [redacted]"},
		{name: "the longer one", text: "password!", want: "[redacted]!"},
		{name: "one that begins before", text: "a password b", from: 6, want: " b"},
		{name: "one that ends behind", text: "a password b", cut: 6, want: "a [redacted]"},
		{name: "one that is all before", text: "pass on", from: 5, want: "on"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			to := len(tc.text) - tc.cut

			assert.Equal(t, tc.want, redact.Between([]byte(tc.text), tc.from, to, []string{"password", "pass"}))
		})
	}
}
