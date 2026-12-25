package repofile

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
	"github.com/go-git/go-git/v5/plumbing/transport"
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
		name   string
		ref    string
		serves bool
		want   plumbing.Hash
		err    error
	}{
		{name: "none is the head", want: head},
		{name: "an annotated tag is its commit", ref: "annotated", want: peeled},
		{name: "a light tag", ref: "light", want: tagged},
		{name: "a tag before a branch", ref: "both", want: tagged},
		{name: "a branch", ref: "main", want: branch},
		{name: "a commit the server serves", ref: branch.String(), serves: true, want: branch},
		{name: "a commit it doesn't serve", ref: branch.String(), err: ErrNoRef},
		{name: "half a commit", ref: branch.String()[:7], serves: true, err: ErrNoRef},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			offer.Capabilities = capabilities(t, tc.serves)

			got, err := commitOf(offer, tc.ref)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestIsHostFailure(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "a status", err: plumbing.NewUnexpectedError(errors.New("429")), want: true},
		{name: "the network", err: &url.Error{Op: "Post", Err: errors.New("reset")}, want: true},
		{name: "a denial", err: transport.ErrAuthorizationFailed, want: true},
		{name: "an answer of git", err: errors.New("not our ref")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, isHostFailure(fmt.Errorf("fetch: %w", tc.err)))
		})
	}
}

func hash(
	digit string,
) plumbing.Hash {
	return plumbing.NewHash(digit + "000000000000000000000000000000000000000")
}

func capabilities(
	t *testing.T,
	servesCommits bool,
	others ...capability.Capability,
) *capability.List {
	t.Helper()
	offered := capability.NewList()
	if servesCommits {
		others = append(others, capability.AllowReachableSHA1InWant)
	}
	for _, other := range others {
		require.NoError(t, offered.Set(other))
	}
	return offered
}
