package manifold

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

func TestResolveArrowAtCommit_WhatTheRefCannotChange_IsAskedOnce(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
	}{
		{name: "the repository is too large", err: resolver.ErrRepositoryTooLarge},
		{name: "the manifest is too large", err: resolver.ErrManifestTooLarge},
		{name: "the host asks to wait", err: &resolver.HostBusyError{RetryAfter: time.Minute}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			const commit = "9dd0b18"
			ns := domain.Namespace("git.example.org/u/r@stable")
			rsv := &stubResolver{arrowErr: tc.err}

			_, _, _, err := commitManifold(rsv, nil).ResolveArrowAtCommit(context.Background(), ns, "v1.0.0", commit)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, []domain.Namespace{ns.WithRef(commit)}, rsv.arrowRequests)
		})
	}
}
