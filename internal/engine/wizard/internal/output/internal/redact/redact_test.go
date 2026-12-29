package redact_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/redact"
)

func TestValues(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		text    string
		secrets []string
		want    string
	}{
		{name: "none", text: "plain", want: "plain"},
		{name: "every place", text: "pass1 and pass1", secrets: []string{"pass1"}, want: "[redacted] and [redacted]"},
		{name: "the longer one first", text: "pass1word", secrets: []string{"pass1", "pass1word"}, want: "[redacted]"},
		{name: "too short to tell", text: "a 123 b", secrets: []string{"123", ""}, want: "a 123 b"},
		{name: "each line of a key", text: "BEGIN\nabcdef\r\nEND", secrets: []string{"BEGIN\nabcdef\r\nEND"}, want: "[redacted]\n[redacted]\r\nEND"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, redact.Values(tc.text, tc.secrets))
		})
	}
}
