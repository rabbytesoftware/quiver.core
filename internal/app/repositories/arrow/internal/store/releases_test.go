package store_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const jira = domain.Namespace("github.com/acme/jira@stable")

func releasedUpTo(
	minor int,
) domain.RefSnapshot {
	tags := map[string]string{}
	for i := range minor + 1 {
		tags[fmt.Sprintf("v1.%d.0", i)] = fmt.Sprintf("c%d", i)
	}
	return domain.RefSnapshot{Tags: tags}
}

type releaseHost struct {
	*mocks.Manifold

	read []string
	errs map[string]error
}

func newReleaseHost(
	minor int,
) *releaseHost {
	h := &releaseHost{errs: map[string]error{}}
	h.Manifold = &mocks.Manifold{SnapshotResult: releasedUpTo(minor), ResolveArrowAtCommitFn: h.serve}
	return h
}

func (h *releaseHost) serve(
	_ context.Context,
	_ domain.Namespace,
	ref string,
	_ string,
) (*domain.Arrow, []byte, string, error) {
	h.read = append(h.read, ref)
	return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: ref}}, []byte("raw"), "arrow.yaml", h.errs[ref]
}

func accepting(
	names ...string,
) func(context.Context, *domain.Arrow) (bool, error) {
	accepted := map[string]bool{}
	for _, name := range names {
		accepted[name] = true
	}
	return func(_ context.Context, arrow *domain.Arrow) (bool, error) { return accepted[arrow.Name], nil }
}

func releaseAt(
	ref string,
	commit string,
) *domain.Arrow {
	return &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{Name: ref}, SelectorKind: domain.SelectorOrderedChannel,
		Resolved: domain.Resolved{Ref: ref, Commit: commit, Fingerprint: commit},
	}
}

func TestNewestAccepted(
	t *testing.T,
) {
	broken := map[string]error{"v1.3.0": resolver.ErrManifestNotFound, "v1.2.0": ruleset.ErrInvalidManifest}
	unread := fmt.Errorf("%w: a schema nobody knows", manifold.ErrInvalidManifest)
	unwritten := map[string]error{"v1.3.0": unread, "v1.2.0": ruleset.ErrNoSupportedPlatform}
	testCases := []struct {
		name     string
		minor    int
		check    func(context.Context, *domain.Arrow) (bool, error)
		errs     map[string]error
		want     *domain.Arrow
		wantRead []string
	}{
		{"the newest", 3, accepting("v1.3.0", "v1.0.0"), nil, releaseAt("v1.3.0", "c3"), []string{"v1.3.0"}},
		{"the first older one", 3, accepting("v1.1.0", "v1.0.0"), nil, releaseAt("v1.1.0", "c1"), []string{"v1.3.0", "v1.2.0", "v1.1.0"}},
		{"none", 1, accepting(), nil, nil, []string{"v1.1.0", "v1.0.0"}},
		{"one behind two that cannot be used", 3, accepting("v1.1.0"), broken, releaseAt("v1.1.0", "c1"), []string{"v1.3.0", "v1.2.0", "v1.1.0"}},
		{"one behind two that cannot be read here", 3, accepting("v1.1.0"), unwritten, releaseAt("v1.1.0", "c1"), []string{"v1.3.0", "v1.2.0", "v1.1.0"}},
		{
			"the eleventh isn't read", 10, accepting("v1.0.0"), nil, nil,
			[]string{"v1.10.0", "v1.9.0", "v1.8.0", "v1.7.0", "v1.6.0", "v1.5.0", "v1.4.0", "v1.3.0", "v1.2.0", "v1.1.0"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			host := newReleaseHost(tc.minor)
			host.errs = tc.errs

			got, err := openHeld(t, nil, host.Manifold).NewestAccepted(t.Context(), jira, domain.SelectorOrderedChannel, tc.check)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantRead, host.read)
		})
	}
}

func TestNewerAccepted(
	t *testing.T,
) {
	ahead := domain.Available{Ref: "main", Commit: "c9"}
	testCases := []struct {
		name      string
		kind      domain.SelectorKind
		installed domain.Resolved
		check     func(context.Context, *domain.Arrow) (bool, error)
		want      *domain.Arrow
		wantRead  []string
	}{
		{"the newest", domain.SelectorOrderedChannel, domain.Resolved{Ref: "v1.1.0", Commit: "c1"}, accepting("v1.3.0"), releaseAt("v1.3.0", "c3"), []string{"v1.3.0"}},
		{"one between", domain.SelectorOrderedChannel, domain.Resolved{Ref: "v1.1.0", Commit: "c1"}, accepting("v1.2.0"), releaseAt("v1.2.0", "c2"), []string{"v1.3.0", "v1.2.0"}},
		{"none that is newer", domain.SelectorOrderedChannel, domain.Resolved{Ref: "v1.1.0", Commit: "c1"}, accepting("v1.1.0"), nil, []string{"v1.3.0", "v1.2.0"}},
		{"its own that moved", domain.SelectorOrderedChannel, domain.Resolved{Ref: "v1.3.0", Commit: "c0"}, accepting("v1.3.0"), releaseAt("v1.3.0", "c3"), []string{"v1.3.0"}},
		{"it has the newest", domain.SelectorOrderedChannel, domain.Resolved{Ref: "v1.3.0", Commit: "c3"}, accepting("v1.3.0"), nil, nil},
		{"it isn't listed any more", domain.SelectorOrderedChannel, domain.Resolved{Ref: "v1.1.5", Commit: "x"}, accepting("v1.2.0", "v1.1.0"), releaseAt("v1.2.0", "c2"), []string{"v1.3.0", "v1.2.0"}},
		{"it isn't listed any more and only older ones fit", domain.SelectorOrderedChannel, domain.Resolved{Ref: "v1.1.5", Commit: "x"}, accepting("v1.1.0"), nil, []string{"v1.3.0", "v1.2.0"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			host := newReleaseHost(3)
			current := domain.Arrow{Namespace: jira, SelectorKind: tc.kind, Resolved: tc.installed}

			got, err := openHeld(t, nil, host.Manifold).NewerAccepted(t.Context(), current, ahead, tc.check)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantRead, host.read)
		})
	}
}

func TestNewerAccepted_ABranchHasOneRelease(
	t *testing.T,
) {
	host := newReleaseHost(1)
	current := domain.Arrow{Namespace: jira.BareNamespace() + "@main", SelectorKind: domain.SelectorBranchChannel, Resolved: domain.Resolved{Ref: "main", Commit: "c8"}}

	got, err := openHeld(t, nil, host.Manifold).NewerAccepted(t.Context(), current, domain.Available{Ref: "main", Commit: "c9"}, accepting("main"))

	require.NoError(t, err)
	assert.Equal(t, "c9", got.Resolved.Commit)
	host.SnapshotErr = assert.AnError
	_, err = openHeld(t, nil, host.Manifold).NewerAccepted(t.Context(), current, domain.Available{}, accepting())
	assert.ErrorIs(t, err, assert.AnError)
}

func TestNewestAccepted_WhatCannotBeAskedIsAnError(
	t *testing.T,
) {
	down := errors.New("the host is down")
	testCases := []struct {
		name   string
		change func(host *releaseHost)
		check  func(context.Context, *domain.Arrow) (bool, error)
	}{
		{"the releases", func(host *releaseHost) { host.SnapshotErr = down }, accepting()},
		{"a manifest", func(host *releaseHost) { host.errs["v1.1.0"] = down }, accepting()},
		{"the parent", func(*releaseHost) {}, func(context.Context, *domain.Arrow) (bool, error) { return false, down }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			host := newReleaseHost(1)
			tc.change(host)

			got, err := openHeld(t, nil, host.Manifold).NewestAccepted(t.Context(), jira, domain.SelectorOrderedChannel, tc.check)

			require.ErrorIs(t, err, down)
			assert.Nil(t, got)
		})
	}
}

func TestCacheRelease(
	t *testing.T,
) {
	v, host := realVault(t), newReleaseHost(1)
	r := openHeld(t, v, host.Manifold)

	require.NoError(t, r.CacheRelease(t.Context(), jira, domain.Available{Ref: "v1.0.0", Commit: "c0"}))
	held, err := v.GetArrow(t.Context(), jira)

	require.NoError(t, err)
	assert.Equal(t, "v1.0.0", held.Ref)
	assert.Equal(t, "c0", held.Commit)
	host.errs["v1.1.0"] = resolver.ErrManifestNotFound
	require.ErrorIs(t, r.CacheRelease(t.Context(), jira, domain.Available{Ref: "v1.1.0", Commit: "c1"}), apperrors.ErrNotFound)
}
