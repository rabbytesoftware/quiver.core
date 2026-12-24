package shelltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVariablesOf(
	t *testing.T,
) {
	testCases := []struct {
		name string
		kept []string
		want map[string]string
	}{
		{"none", nil, map[string]string{}},
		{"plain names", []string{"REF", "_DATA_1"}, map[string]string{"REF": "${REF}", "_DATA_1": "${_DATA_1}"}},
		{"with a default", []string{"DIR:-/"}, map[string]string{"DIR": "${DIR:-/}"}},
		{"the plain one first", []string{"DIR", "DIR:-/"}, map[string]string{"DIR": "${DIR}"}},
		{"the plain one last", []string{"DIR:-/", "DIR"}, map[string]string{"DIR": "${DIR}"}},
		{"a host the shell reads as a default", []string{"my-host.com/a/b.MARK"}, map[string]string{"my": "${my-host.com/a/b.MARK}"}},
		{"a host", []string{"github.com/a/b.MARK"}, map[string]string{}},
		{"no variable", []string{"", "1", "@", "é"}, map[string]string{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, variablesOf(tc.kept))
		})
	}
}
