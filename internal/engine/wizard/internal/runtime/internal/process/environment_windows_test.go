//go:build windows

package process

import (
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvironmentBlock_IsSortedByNameAndEndsTwice(
	t *testing.T,
) {
	tests := map[string]struct {
		entries []string
		want    string
	}{
		"nothing":         {nil, "\x00\x00"},
		"without case":    {[]string{"b=1", "A=2", "a_b=3"}, "A=2\x00a_b=3\x00b=1\x00\x00"},
		"a drive's place": {[]string{"X=1", `=C:=C:\work`}, "=C:=C:\\work\x00X=1\x00\x00"},
		"any letter":      {[]string{"X=é😀"}, "X=é😀\x00\x00"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			block, err := environmentBlock(tc.entries)

			require.NoError(t, err)
			assert.Equal(t, tc.want, string(utf16.Decode(block)))
		})
	}
	_, err := environmentBlock([]string{"A=1\x00B=2"})
	assert.Error(t, err)
}
