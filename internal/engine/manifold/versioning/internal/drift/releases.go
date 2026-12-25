package drift

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	resolvers "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers"
	sel "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/versioning/internal/selector"
)

func Releases(
	kind domain.SelectorKind,
	selector string,
	snap domain.RefSnapshot,
) []domain.Available {
	switch kind {
	case domain.SelectorChannel, domain.SelectorOrderedChannel:
		channel, _ := sel.FindChannel(selector, snap)
		return taggedIn(channel.Members, snap)
	case domain.SelectorConstraint:
		return matching(selector, snap)
	case domain.SelectorPin, domain.SelectorTagPin, domain.SelectorBranchPin,
		domain.SelectorPointerChannel, domain.SelectorBranchChannel, domain.SelectorCommit:
	}
	return nil
}

func NewerReleases(
	kind domain.SelectorKind,
	selector string,
	installed domain.Resolved,
	ahead domain.Available,
	snap domain.RefSnapshot,
) []domain.Available {
	releases := Releases(kind, selector, snap)
	if len(releases) == 0 {
		return []domain.Available{ahead}
	}
	at := slices.IndexFunc(releases, func(release domain.Available) bool { return release.Ref == installed.Ref })
	if at < 0 {
		return withoutOlder(kind, installed.Ref, releases)
	}
	if releases[at].Commit != installed.Commit {
		at++
	}
	return releases[:at]
}

func withoutOlder(
	kind domain.SelectorKind,
	installed string,
	releases []domain.Available,
) []domain.Available {
	return slices.DeleteFunc(releases, func(release domain.Available) bool {
		return outranks(kind, installed, release.Ref)
	})
}

func matching(
	pattern string,
	snap domain.RefSnapshot,
) []domain.Available {
	matched, err := resolvers.Matches(sel.SortedTags(snap), pattern)
	if err != nil {
		return nil
	}
	return taggedIn(matched, snap)
}

func taggedIn(
	tags []string,
	snap domain.RefSnapshot,
) []domain.Available {
	releases := make([]domain.Available, len(tags))
	for i, tag := range tags {
		releases[i] = domain.Available{Ref: tag, Commit: snap.Tags[tag]}
	}
	return releases
}
