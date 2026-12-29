package commands_test

import (
	"context"
	"testing"
	"time"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

var checkedAt = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

func TestRecordStars_ReplacesTheNumberAndItsTime(
	t *testing.T,
) {
	ns := testNs()
	testCases := []struct {
		name    string
		current domain.Arrow
		stars   *int
		want    domain.Arrow
	}{
		{
			name:    "learned again",
			current: domain.Arrow{Namespace: ns, UserInstalled: true, Stars: new(100), StarsCheckedAt: checkedAt.Add(-time.Hour)},
			stars:   new(120),
			want:    domain.Arrow{Namespace: ns, UserInstalled: true, Stars: new(120), StarsCheckedAt: checkedAt},
		},
		{
			name:    "learned nothing",
			current: domain.Arrow{Namespace: ns},
			want:    domain.Arrow{Namespace: ns, StarsCheckedAt: checkedAt},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			command := commands.RecordStars{Namespace: ns, Stars: tc.stars, CheckedAt: checkedAt}

			require.NoError(t, command.Validate(&tc.current))
			assert.Equal(t, tc.want, command.EmitEvent(&tc.current))
		})
	}
}

func TestRecordStars_IsRefused(
	t *testing.T,
) {
	ns := testNs()
	testCases := []struct {
		name    string
		current *domain.Arrow
	}{
		{name: "the row is gone"},
		{
			name:    "the row was checked later than this",
			current: &domain.Arrow{Namespace: ns, Stars: new(130), StarsCheckedAt: checkedAt.Add(time.Second)},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			command := commands.RecordStars{Namespace: ns, Stars: new(120), CheckedAt: checkedAt}

			require.ErrorIs(t, command.Validate(tc.current), asynxModels.ErrValidation)
		})
	}
}

func TestRecordStars_CommandContract(
	t *testing.T,
) {
	command := commands.RecordStars{Namespace: testNs()}

	assert.Equal(t, "github.com/user/repo@v1.0.0", command.AggregateID())
	assert.Equal(t, "arrow.stars_checked.github.com/user/repo@v1.0.0", command.EventName())
	assert.True(t, command.ShouldSnapshot())
}

func TestStars_EveryOtherCommandKeepsThem(
	t *testing.T,
) {
	ns := testNs()
	testCases := []struct {
		name    string
		command asynxModels.Command[domain.Arrow]
	}{
		{name: "user installed", command: commands.SetUserInstalled{Namespace: ns}},
		{name: "installed", command: commands.MarkInstalled{Namespace: ns, InstalledAt: checkedAt}},
		{name: "uninstalled", command: commands.MarkUninstalled{Namespace: ns}},
		{name: "last used", command: commands.MarkLastUsed{Namespace: ns, LastUsedAt: checkedAt}},
		{name: "available", command: commands.RecordAvailable{Namespace: ns}},
		{name: "manifest refreshed", command: commands.RefreshManifest{Namespace: ns}},
		{name: "advanced", command: commands.AdvanceArrow{Namespace: ns, Resolved: domain.Resolved{Ref: "v2"}}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := buildAsynx(t)
			_, err := ax.SendWait(context.Background(), commands.AddArrow{Namespace: ns, Stars: new(120), StarsCheckedAt: checkedAt})
			require.NoError(t, err)

			_, err = ax.SendWait(context.Background(), tc.command)
			require.NoError(t, err)

			got, err := ax.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, new(120), got.Stars)
			assert.Equal(t, checkedAt, got.StarsCheckedAt)
		})
	}
}
