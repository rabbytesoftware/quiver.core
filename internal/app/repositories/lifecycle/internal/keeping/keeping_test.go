package keeping

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const wantServer = "want github.com/acme/server@stable"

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
		{"the table names an installed arrow", domain.Arrow{}, func(f *family) { f.needs = []domain.Namespace{idle, maps} }, "", true, nil},
		{"the table names one that isn't installed", domain.Arrow{}, func(f *family) { f.needs = []domain.Namespace{idle} }, "", false, nil},
		{"the table names the one that leaves", domain.Arrow{}, func(f *family) { f.needs = []domain.Namespace{maps} }, maps, false, nil},
		{"the table can't be read", domain.Arrow{}, failing("needs"), "", false, assert.AnError},
		{"the state of who needs it can't be read", domain.Arrow{}, func(f *family) {
			f.needs, f.errors["state"] = []domain.Namespace{idle}, assert.AnError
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
			family.rows = []domain.Arrow{{Namespace: maps, Targets: map[domain.OS]domain.Target{
				tc.platform: {Tools: []domain.DependencyEdge{{Namespace: tc.names}}},
			}}}

			needed, err := family.keeping().IsNeeded(t.Context(), domain.Arrow{Namespace: server}, "")

			require.NoError(t, err)
			assert.Equal(t, tc.want, needed)
		})
	}
}
