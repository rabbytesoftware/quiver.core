package extension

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

			err := family.extensions().MarkParent(t.Context(), maps)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.wantCalls, family.recorded())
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

			needed, err := family.extensions().NeedsParent(t.Context(), server)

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

			_, err := family.extensions().NeedsParent(t.Context(), server)

			assert.ErrorIs(t, err, assert.AnError)
		})
	}
}
