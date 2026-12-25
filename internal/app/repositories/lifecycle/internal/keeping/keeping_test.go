package keeping

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const wantServer = "want github.com/acme/server@stable"

var installedAt = time.Unix(1, 0)

func TestMarkParent(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		parents   map[domain.Namespace]domain.Namespace
		failing   string
		wantCalls []string
		want      error
	}{
		{"an extension", map[domain.Namespace]domain.Namespace{maps: server}, "", []string{wantServer}, nil},
		{"an ordinary arrow", nil, "", nil, nil},
		{"the link cannot be read", nil, "parent", nil, assert.AnError},
		{"the mark cannot be written", map[domain.Namespace]domain.Namespace{maps: server}, wantServer, []string{wantServer}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.parents, family.errors[tc.failing] = tc.parents, assert.AnError

			err := family.keeping().MarkParent(t.Context(), maps)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.wantCalls, family.calls)
		})
	}
}

func TestNeedsParent(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		linked []domain.Namespace
		jobs   map[domain.Namespace]bool
		want   bool
	}{
		{"nobody", nil, nil, false},
		{"one that was cancelled", []domain.Namespace{idle}, nil, false},
		{"one that waits", []domain.Namespace{idle}, map[domain.Namespace]bool{idle: true}, true},
		{"one that is installed", []domain.Namespace{idle, maps}, nil, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.linked, family.jobs = tc.linked, tc.jobs

			needed, err := family.keeping().NeedsParent(t.Context(), server)

			require.NoError(t, err)
			assert.Equal(t, tc.want, needed)
		})
	}
}

func TestNeedsParent_WhatCannotBeReadIsAnError(
	t *testing.T,
) {
	for _, unreadable := range []string{"extensions", "state", "job"} {
		t.Run(unreadable, func(t *testing.T) {
			family := newFamily()
			family.errors[unreadable] = assert.AnError

			_, err := family.keeping().NeedsParent(t.Context(), server)

			assert.ErrorIs(t, err, assert.AnError)
		})
	}
}

func TestIsNeeded(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrow   domain.Arrow
		change  func(family *family)
		leaving domain.Namespace
		want    bool
		err     error
	}{
		{"nobody needs it", domain.Arrow{}, func(*family) {}, "", false, nil},
		{"the person asked for it", domain.Arrow{UserInstalled: true}, failing("extensions"), "", true, nil},
		{"an extension needs it", domain.Arrow{}, func(f *family) { f.linked = []domain.Namespace{maps} }, "", true, nil},
		{"that can't be read", domain.Arrow{}, failing("extensions"), "", false, assert.AnError},
		{"one that names it is installed", domain.Arrow{}, namedBy(maps), "", true, nil},
		{"only the one that leaves names it", domain.Arrow{}, namedBy(maps), maps, false, nil},
		{"the state of who names it can't be read", domain.Arrow{}, func(f *family) {
			namedBy(idle)(f)
			f.errors["state"] = assert.AnError
		}, "", true, nil},
		{"the library can't be read", domain.Arrow{}, failing("library"), "", false, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.linked, tc.arrow.Namespace = nil, server
			tc.change(family)

			needed, err := family.keeping().IsNeeded(t.Context(), tc.arrow, tc.leaving)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, needed)
		})
	}
}

func namedBy(
	ns domain.Namespace,
) func(
	family *family,
) {
	return func(
		family *family,
	) {
		family.rows = []domain.Arrow{{Namespace: server}, naming(ns, domain.OSLinuxAMD64, server)}
	}
}

func naming(
	by domain.Namespace,
	platform domain.OS,
	named domain.Namespace,
) domain.Arrow {
	return domain.Arrow{Namespace: by, Targets: map[domain.OS]domain.Target{
		platform: {Tools: []domain.DependencyEdge{{Namespace: named}}},
	}}
}

func failing(
	call string,
) func(
	family *family,
) {
	return func(
		family *family,
	) {
		family.errors[call] = assert.AnError
	}
}

func TestIsNeeded_WhoseManifestCounts(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		names    domain.Namespace
		platform domain.OS
		state    domain.ArrowState
		want     bool
	}{
		{"an installed arrow that names it", server, domain.OSLinuxAMD64, domain.ArrowStateRunning, true},
		{"one that is being installed", server, domain.OSLinuxAMD64, domain.ArrowStateInstalling, true},
		{"one that names any version", server.BareNamespace(), domain.OSLinuxAMD64, domain.ArrowStateReady, true},
		{"one that names another selector", server.WithRef("v2.*"), domain.OSLinuxAMD64, domain.ArrowStateReady, false},
		{"one that names it for another system", server, domain.OSWindowsAMD64, domain.ArrowStateReady, false},
		{"one that isn't installed", server, domain.OSLinuxAMD64, domain.ArrowStateAbsent, false},
		{"one that was removed", server, domain.OSLinuxAMD64, domain.ArrowStateRemoved, false},
		{"one nothing is known of", server, domain.OSLinuxAMD64, "", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.linked, family.states[maps] = nil, tc.state
			family.rows = []domain.Arrow{{Namespace: server}, naming(maps, tc.platform, tc.names)}

			needed, err := family.keeping().IsNeeded(t.Context(), domain.Arrow{Namespace: server}, "")

			require.NoError(t, err)
			assert.Equal(t, tc.want, needed)
		})
	}
}

func TestIsNeeded_ANameWithoutASelector(
	t *testing.T,
) {
	newer := server.WithRef("v2.*")
	testCases := []struct {
		name   string
		asked  domain.Arrow
		beside []domain.Arrow
		want   bool
	}{
		{"keeps every version", domain.Arrow{Namespace: newer, Dropped: true}, []domain.Arrow{{Namespace: server, InstalledAt: installedAt}}, true},
		{"not one an update brought beside it", domain.Arrow{Namespace: newer, Dropped: true, Brought: true}, []domain.Arrow{{Namespace: server, InstalledAt: installedAt}}, false},
		{"one an update brought, when there is no other", domain.Arrow{Namespace: newer, Dropped: true, Brought: true}, nil, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			tc.asked.InstalledAt, family.linked = installedAt, nil
			family.rows = append([]domain.Arrow{tc.asked, naming(maps, domain.OSLinuxAMD64, server.BareNamespace())}, tc.beside...)

			needed, err := family.keeping().IsNeeded(t.Context(), tc.asked, "")

			require.NoError(t, err)
			assert.Equal(t, tc.want, needed)
		})
	}
}

func TestIsNeeded_WhatTheFilesOfAnArrowMayNeed(
	t *testing.T,
) {
	testCases := map[string]struct {
		kept    domain.Namespace
		keeper  domain.Namespace
		leaving domain.Namespace
		want    bool
	}{
		"this version":                {server, maps, "", true},
		"any version":                 {server.BareNamespace(), maps, "", true},
		"another version":             {server.WithRef("v2.*"), maps, "", false},
		"of an arrow that leaves":     {server, maps, maps, false},
		"of one that isn't installed": {server, idle, "", false},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			family := newFamily()
			family.linked = nil
			family.kept = map[domain.Namespace][]domain.Namespace{tc.keeper: {tc.kept}}

			needed, err := family.keeping().IsNeeded(t.Context(), domain.Arrow{Namespace: server}, tc.leaving)

			require.NoError(t, err)
			assert.Equal(t, tc.want, needed)
		})
	}
}

func TestIsNeeded_ACommitIsKeptInAnyCase(
	t *testing.T,
) {
	family := newFamily()
	family.linked = nil
	family.kept = map[domain.Namespace][]domain.Namespace{maps: {server.WithRef("89ABCDEF0123456789ABCDEF0123456789ABCDEF")}}

	needed, err := family.keeping().IsNeeded(t.Context(), domain.Arrow{Namespace: server.WithRef("89abcdef0123456789abcdef0123456789abcdef")}, "")

	require.NoError(t, err)
	assert.True(t, needed)
}

func TestIsNeeded_KeepersThatCannotBeRead(
	t *testing.T,
) {
	for _, call := range []string{"rows", "runtime"} {
		t.Run(call, func(t *testing.T) {
			family := newFamily()
			family.linked, family.errors[call] = nil, assert.AnError

			needed, err := family.keeping().IsNeeded(t.Context(), domain.Arrow{Namespace: server}, "")

			require.ErrorIs(t, err, assert.AnError)
			assert.False(t, needed)
		})
	}
}
