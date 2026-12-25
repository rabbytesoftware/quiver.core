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

func TestIsWanted(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrow   domain.Arrow
		linked  []domain.Namespace
		failing string
		want    bool
		err     error
	}{
		{"the person asked for it", domain.Arrow{UserInstalled: true}, nil, "extensions", true, nil},
		{"an extension needs it", domain.Arrow{Namespace: server}, []domain.Namespace{maps}, "", true, nil},
		{"nobody does", domain.Arrow{Namespace: server}, nil, "", false, nil},
		{"that cannot be read", domain.Arrow{Namespace: server}, nil, "extensions", false, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.linked, family.errors[tc.failing] = tc.linked, assert.AnError

			wanted, err := family.keeping().IsWanted(t.Context(), tc.arrow)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, wanted)
		})
	}
}
