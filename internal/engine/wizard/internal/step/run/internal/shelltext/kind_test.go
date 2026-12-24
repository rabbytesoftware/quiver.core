package shelltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKind(
	t *testing.T,
) {
	testCases := []struct {
		name         string
		kind         kind
		runsCommands bool
		readsNothing bool
	}{
		{"command", command, true, false},
		{"backtick", backtick, true, false},
		{"double quotes", double, false, false},
		{"arithmetic", arithmetic, false, false},
		{"single quotes", single, false, true},
		{"comment", comment, false, true},
		{"document", document, false, false},
		{"quoted document", quotedDocument, false, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.runsCommands, tc.kind.runsCommands())
			assert.Equal(t, tc.readsNothing, tc.kind.readsNothing())
		})
	}
}
