package drift

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestReleases(
	t *testing.T,
) {
	snap := domain.RefSnapshot{
		Head:     "main",
		Branches: map[string]string{"main": "c0"},
		Tags:     map[string]string{"v1.9.0": "c1", "v1.10.0": "c2", "v2.0.0": "c3", "nightly-latest": "c4"},
	}
	one, ten, two := domain.Available{Ref: "v1.9.0", Commit: "c1"}, domain.Available{Ref: "v1.10.0", Commit: "c2"}, domain.Available{Ref: "v2.0.0", Commit: "c3"}
	testCases := []struct {
		name     string
		kind     domain.SelectorKind
		selector string
		want     []domain.Available
	}{
		{"a channel", domain.SelectorOrderedChannel, "stable", []domain.Available{two, ten, one}},
		{"a channel of an older row", domain.SelectorChannel, "stable", []domain.Available{two, ten, one}},
		{"a channel that is gone", domain.SelectorOrderedChannel, "beta", []domain.Available{}},
		{"a constraint", domain.SelectorConstraint, "v1.*", []domain.Available{ten, one}},
		{"a constraint nothing matches", domain.SelectorConstraint, "v3.*", []domain.Available{}},
		{"a constraint that is none", domain.SelectorConstraint, "v[", nil},
		{"a pin", domain.SelectorTagPin, "v1.9.0", nil},
		{"a tag that moves", domain.SelectorPointerChannel, "nightly-latest", nil},
		{"a commit", domain.SelectorCommit, "c1c1c1c", nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Releases(tc.kind, tc.selector, snap))
		})
	}
}

func TestNewerReleases(
	t *testing.T,
) {
	snap := domain.RefSnapshot{Tags: map[string]string{"v1.9.0": "c1", "v1.10.0": "c2", "v2.0.0": "c3"}}
	one, ten, two := domain.Available{Ref: "v1.9.0", Commit: "c1"}, domain.Available{Ref: "v1.10.0", Commit: "c2"}, domain.Available{Ref: "v2.0.0", Commit: "c3"}
	ahead := domain.Available{Ref: "main", Commit: "c9"}
	testCases := []struct {
		name      string
		kind      domain.SelectorKind
		selector  string
		installed domain.Resolved
		want      []domain.Available
	}{
		{"above the installed one", domain.SelectorOrderedChannel, "stable", domain.Resolved{Ref: "v1.9.0", Commit: "c1"}, []domain.Available{two, ten}},
		{"the installed one moved", domain.SelectorOrderedChannel, "stable", domain.Resolved{Ref: "v1.10.0", Commit: "x"}, []domain.Available{two, ten}},
		{"the installed one is the newest", domain.SelectorOrderedChannel, "stable", domain.Resolved{Ref: "v2.0.0", Commit: "c3"}, []domain.Available{}},
		{"a channel without the installed one", domain.SelectorOrderedChannel, "stable", domain.Resolved{Ref: "v1.9.5", Commit: "x"}, []domain.Available{two, ten}},
		{"a channel with only older ones", domain.SelectorOrderedChannel, "stable", domain.Resolved{Ref: "v3.0.0", Commit: "x"}, []domain.Available{}},
		{"a constraint without the installed one", domain.SelectorConstraint, "v1.*", domain.Resolved{Ref: "v1.9.5", Commit: "x"}, []domain.Available{ten}},
		{"no telling which is older", domain.SelectorOrderedChannel, "stable", domain.Resolved{Ref: "first", Commit: "x"}, []domain.Available{two, ten, one}},
		{"a branch", domain.SelectorBranchChannel, "main", domain.Resolved{Ref: "main", Commit: "c8"}, []domain.Available{ahead}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, NewerReleases(tc.kind, tc.selector, tc.installed, ahead, snap))
		})
	}
}
