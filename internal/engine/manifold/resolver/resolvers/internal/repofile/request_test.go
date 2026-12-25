package repofile

import (
	"testing"

	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithoutFiles(
	t *testing.T,
) {
	testCases := []struct {
		name          string
		servesCommits bool
		offered       []capability.Capability
		want          packp.Filter
	}{
		{name: "a server that knows it", servesCommits: true, offered: []capability.Capability{capability.Filter}, want: packp.FilterBlobNone()},
		{name: "one that wouldn't serve the file afterwards", offered: []capability.Capability{capability.Filter}},
		{name: "one that can't filter", servesCommits: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			offer := packp.NewAdvRefs()
			offer.Capabilities = capabilities(t, tc.servesCommits, tc.offered...)

			request, err := withoutFiles(offer, hash("1"))

			require.NoError(t, err)
			assert.Equal(t, tc.want, request.Filter)
			assert.Equal(t, tc.want != "", request.Capabilities.Supports(capability.Filter))
			assert.Equal(t, packp.DepthCommits(1), request.Depth)
			assert.Contains(t, request.Wants, hash("1"))
		})
	}
}
