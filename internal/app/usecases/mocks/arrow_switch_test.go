package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockArrow_FetchVersion_AnswersWithWhatWasAsked(
	t *testing.T,
) {
	arrow := &mocks.MockArrow{}
	arrow.GuardNames(nil)

	got, err := arrow.FetchVersion(t.Context(), "github.com/u/r@nightly")

	require.NoError(t, err)
	assert.Equal(t, manifest.Fetched{
		Arrow:   &domain.Arrow{Namespace: "github.com/u/r@nightly"},
		Release: domain.Available{Ref: "nightly", Commit: "c9"},
	}, got)

	require.NoError(t, arrow.ReleaseName(t.Context(), "github.com/u/r@nightly"))
	again, err := arrow.RefetchVersion(t.Context(), "github.com/u/r@nightly", domain.Available{Ref: "nightly", Commit: "c8"})
	require.NoError(t, err)
	assert.Equal(t, domain.Available{Ref: "nightly", Commit: "c8"}, again.Release)
}
