package shelltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNameAtStart(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		text   string
		want   string
		isName bool
	}{
		{"a name", "${REF}/x", "REF", true},
		{"a name in a default", "${DIR:-${HOME}/x}/y", "DIR:-${HOME}/x", true},
		{"a command in a default", `${DIR:-$(dirname "${0}")}"`, `DIR:-$(dirname "${0}")`, true},
		{"braces that don't match", "${DIR:-{}x", "DIR:-{", true},
		{"no end", "${REF", "", false},
		{"no name", "REF}", "", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			name, isName := nameAtStart(tc.text)

			assert.Equal(t, tc.want, name)
			assert.Equal(t, tc.isName, isName)
		})
	}
}
