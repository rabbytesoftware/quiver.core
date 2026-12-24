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
