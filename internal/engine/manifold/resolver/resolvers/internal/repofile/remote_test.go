package repofile

import (
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommitOf(
	t *testing.T,
) {
	head, tagged, peeled, branch := hash("1"), hash("2"), hash("3"), hash("4")
	offer := packp.NewAdvRefs()
	offer.Head = &head
	offer.References = map[string]plumbing.Hash{
		"refs/tags/annotated": tagged,
		"refs/tags/light":     tagged,
		"refs/tags/both":      tagged,
		"refs/heads/both":     branch,
		"refs/heads/main":     branch,
	}
	offer.Peeled = map[string]plumbing.Hash{"refs/tags/annotated": peeled}

	testCases := []struct {
		name string
		ref  string
		want plumbing.Hash
		err  error
	}{
		{name: "none is the head", want: head},
		{name: "an annotated tag is its commit", ref: "annotated", want: peeled},
		{name: "a light tag", ref: "light", want: tagged},
		{name: "a tag before a branch", ref: "both", want: tagged},
		{name: "a branch", ref: "main", want: branch},
		{name: "a commit is neither", ref: branch.String(), err: ErrNoRef},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			got, err := commitOf(offer, tc.ref)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func hash(
	digit string,
) plumbing.Hash {
	return plumbing.NewHash(digit + "000000000000000000000000000000000000000")
}
