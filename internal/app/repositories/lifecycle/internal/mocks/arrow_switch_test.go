package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockSwitchedArrow_RemembersWhatItWasSwitchedTo(
	t *testing.T,
) {
	const next = domain.Namespace("github.com/u/r@nightly")
	arrow := &mocks.MockSwitchedArrow{}

	got, err := arrow.FetchVersion(t.Context(), next)
	require.NoError(t, err)
	assert.Equal(t, domain.Available{Ref: "nightly", Commit: "c9"}, got.Release)
	require.NoError(t, arrow.Retarget(t.Context(), "github.com/u/r@stable", next, models.Release{}))
	require.NoError(t, arrow.RecordUsage(t.Context(), next))
	assert.Equal(t, []domain.Namespace{next}, arrow.Retargeted)

	arrow.FetchVersionFn = func(context.Context, domain.Namespace) (manifest.Fetched, error) {
		return manifest.Fetched{}, assert.AnError
	}
	_, err = arrow.FetchVersion(t.Context(), next)
	assert.ErrorIs(t, err, assert.AnError)

	require.NoError(t, arrow.ReleaseName(t.Context(), next))
	again, err := arrow.RefetchVersion(t.Context(), next, domain.Available{Ref: "nightly", Commit: "c8"})
	require.NoError(t, err)
	assert.Equal(t, domain.Available{Ref: "nightly", Commit: "c8"}, again.Release)
	arrow.RefetchVersionFn = func(context.Context, domain.Namespace, domain.Available) (manifest.Fetched, error) {
		return manifest.Fetched{}, assert.AnError
	}
	_, err = arrow.RefetchVersion(t.Context(), next, domain.Available{})
	assert.ErrorIs(t, err, assert.AnError)
}
