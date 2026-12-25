package plainvalue_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal/plainvalue"
)

func TestPlainFolder(
	t *testing.T,
) {
	const digest = "0123456789abcdef0123456789abcdef"
	testCases := []struct {
		name   string
		folder string
		want   bool
	}{
		{"a release", "github.com/acme/tool@v1.2.0", true},
		{"what Core escaped", "github.com/acme/tool@feat%2F%4Eew", true},
		{"a name Core cut", "github.com/acme/tool@aaa~" + digest, true},
		{"a tilde of somebody else", "github.com/~acme/tool@v1", false},
		{"a digest that isn't at the end", "github.com/acme/tool@a~" + digest + ";x", false},
		{"a percent sign of somebody else", "github.com/acme/tool@50%x", false},
		{"a second command", "github.com/acme/tool@v1;reboot", false},
		{"a command inside", "github.com/acme/tool@v$(reboot)", false},
		{"a space", "github.com/acme/tool@v1 x", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, plainvalue.PlainFolder(tc.folder))
		})
	}
}
