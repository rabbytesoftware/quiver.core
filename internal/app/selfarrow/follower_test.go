package selfarrow_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/selfarrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type storedSettings struct {
	data    config.ConfigData
	saves   int
	failing map[int]error
}

func (s *storedSettings) Edit(
	change func(
		configured config.ConfigData,
	) (next config.ConfigData, isChanged bool),
) error {
	s.saves++
	next, isChanged := change(s.data)
	if err := s.failing[s.saves]; err != nil || !isChanged {
		return err
	}
	s.data = next
	return nil
}

func stableBuild() selfarrow.Build {
	return selfarrow.Build{Version: "stable-26.5", Commit: "c1", Channel: "stable"}
}

func TestFollower_IsOwn(
	t *testing.T,
) {
	f := selfarrow.NewFollower(nil, nil, nil, stableBuild())

	assert.True(t, f.IsOwn(selfNs()))
	assert.True(t, f.IsOwn("github.com/RabbyteSoftware/Quiver.Core@stable"))
	assert.False(t, f.IsOwn("github.com/rabbytesoftware/quiver.desktop@stable"))
}

func TestFollow_TheRowTheSettingAndTheNextStartAgree(
	t *testing.T,
) {
	cat, ax := newLibrary(t)
	settings := &storedSettings{data: config.Defaults()}
	build := stableBuild()
	require.NoError(t, selfarrow.EnsureRegistered(t.Context(), cat, &mocks.MockRuntime{}, build.Version, build.Commit, build.Channel))

	goBack, err := selfarrow.NewFollower(cat, &mocks.MockRuntime{}, settings, build).Follow(t.Context(), "nightly-latest")
	require.NoError(t, err)

	want := selfNs().WithRef("nightly-latest")
	assert.Equal(t, "nightly-latest", settings.data.Arrows.SelfUpdateChannel)
	assert.Equal(t, []domain.Namespace{want}, library(t, cat))
	moved, err := ax.Get(t.Context(), want.String())
	require.NoError(t, err)
	assert.Equal(t, domain.SelectorChannel, moved.SelectorKind)
	next := selfarrow.Channel(settings.data.Arrows.SelfUpdateChannel, build.Channel)
	require.NoError(t, selfarrow.EnsureRegistered(t.Context(), cat, &mocks.MockRuntime{}, build.Version, build.Commit, next))
	again, err := ax.Get(t.Context(), want.String())
	require.NoError(t, err)
	assert.Equal(t, moved, again)
	assert.Equal(t, []domain.Namespace{want}, library(t, cat))

	require.NoError(t, goBack(t.Context()))
	assert.Empty(t, settings.data.Arrows.SelfUpdateChannel)
	assert.Equal(t, []domain.Namespace{selfNs().WithRef("stable")}, library(t, cat))
}

func TestFollow_ARowThatCannotMove_TakesTheSettingBack(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		failing map[int]error
		setting string
		adopted []domain.Namespace
	}{
		{"the row", nil, "beta", []domain.Namespace{selfNs().WithRef("nightly-latest"), selfNs().WithRef("beta")}},
		{"the setting too", map[int]error{2: assert.AnError}, "nightly-latest", []domain.Namespace{selfNs().WithRef("nightly-latest")}},
		{"the setting in the first place", map[int]error{1: assert.AnError}, "beta", nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			settings := &storedSettings{data: config.Defaults(), failing: tc.failing}
			settings.data.Arrows.SelfUpdateChannel = "beta"
			var adopted []domain.Namespace
			arrows := refusing("nightly-latest", &adopted)

			_, err := selfarrow.NewFollower(arrows, &mocks.MockRuntime{}, settings, stableBuild()).Follow(t.Context(), "nightly-latest")

			require.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, tc.setting, settings.data.Arrows.SelfUpdateChannel)
			assert.Equal(t, tc.adopted, adopted)
		})
	}
}

func refusing(
	channel string,
	adopted *[]domain.Namespace,
) *mocks.MockArrow {
	return &mocks.MockArrow{AdoptFn: func(
		_ context.Context,
		ns domain.Namespace,
		_ domain.SelectorKind,
		_ domain.Resolved,
		_ []byte,
		_ string,
	) error {
		*adopted = append(*adopted, ns)
		if ns.Ref() == channel {
			return assert.AnError
		}
		return nil
	}}
}

func TestFollow_ABuildWithoutAVersion_IsRefused(
	t *testing.T,
) {
	settings := &storedSettings{}

	_, err := selfarrow.NewFollower(nil, nil, settings, selfarrow.Build{Version: "dev"}).Follow(t.Context(), "beta")

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.Zero(t, settings.saves)
}

func TestFollow_ACallerThatLeaves_StopsNothingHalfWay(
	t *testing.T,
) {
	cat, _ := newLibrary(t)
	build := stableBuild()
	require.NoError(t, selfarrow.EnsureRegistered(t.Context(), cat, &mocks.MockRuntime{}, build.Version, build.Commit, build.Channel))
	ctx, leave := context.WithCancel(t.Context())
	leave()

	_, err := selfarrow.NewFollower(cat, &mocks.MockRuntime{}, &storedSettings{data: config.Defaults()}, build).Follow(ctx, "beta")
	require.NoError(t, err)

	assert.Equal(t, []domain.Namespace{selfNs().WithRef("beta")}, library(t, cat))
}
