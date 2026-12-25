package repofile

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLeadsOut(
	t *testing.T,
) {
	testCases := []struct {
		path string
		want bool
	}{
		{path: "docs/ARROW.md"},
		{path: "..hidden/ARROW.md"},
		{path: ".", want: true},
		{path: "..", want: true},
		{path: "../ARROW.md", want: true},
	}
	for _, tc := range testCases {
		t.Run(tc.path, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, leadsOut(tc.path))
		})
	}
}
