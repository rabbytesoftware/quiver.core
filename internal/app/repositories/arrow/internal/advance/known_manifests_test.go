package advance

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestKnownManifests_TheLastTwoOfARowAreKept(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@nightly")
	release := func(commit string) domain.Available { return domain.Available{Ref: "nightly", Commit: commit} }
	known := &knownManifests{byRow: map[domain.Namespace][]manifest.Fetched{}}
	held := func() (commits []string) {
		for _, fetched := range known.byRow[ns] {
			commits = append(commits, fetched.Release.Commit)
		}
		return commits
	}

	for _, commit := range []string{"a", "b", "a", "c"} {
		known.keep(ns, manifest.Fetched{Release: release(commit)})
	}
	assert.Equal(t, []string{"a", "c"}, held())
	_, atOtherRef := known.at(ns, domain.Available{Ref: "stable", Commit: "a"})
	assert.False(t, atOtherRef)

	known.forget(ns)
	assert.Empty(t, held())
}
