package plainvalue_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal/plainvalue"
)

func TestPlainValue(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		value string
		want  bool
	}{
		{"nothing", "", true},
		{"a version", "v1.2.0-rc.1+build_7", true},
		{"a namespace", "github.com/acme/maps@v1:x=y", true},
		{"a hyphen in the middle", "a-b", true},
		{"a hyphen in front is an option", "-rf", false},
		{"a second command", "v1;reboot", false},
		{"a second command between plain ends", "v1&&v2", false},
		{"a command inside", "v$(reboot)", false},
		{"a command in backticks", "`reboot`", false},
		{"a pipe", "a|b", false},
		{"a redirect", "a>b", false},
		{"a space", "a b", false},
		{"a new line", "a\nb", false},
		{"a quote", `a"b`, false},
		{"a backslash", `a\b`, false},
		{"a tilde", "~root", false},
		{"a star", "v1.*", false},
		{"a name to fill in", "${REF}", false},
		{"a letter of another script", "vé", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, plainvalue.PlainValue(tc.value))
		})
	}
}
