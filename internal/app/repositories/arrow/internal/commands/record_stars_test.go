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

func TestRecordStars(
	t *testing.T,
) {
	ns := testNs()
	testCases := []struct {
		name    string
		current *domain.Arrow
		command commands.RecordStars
		want    domain.Arrow
		wantErr error
	}{
		{
			name:    "the number and its time replace the row's",
			current: &domain.Arrow{Namespace: ns, UserInstalled: true, Stars: new(100), StarsCheckedAt: checkedAt.Add(-time.Hour)},
			command: commands.RecordStars{Namespace: ns, Stars: new(120), CheckedAt: checkedAt},
			want:    domain.Arrow{Namespace: ns, UserInstalled: true, Stars: new(120), StarsCheckedAt: checkedAt},
		},
		{
			name:    "a check that learned nothing records its time",
			current: &domain.Arrow{Namespace: ns},
			command: commands.RecordStars{Namespace: ns, CheckedAt: checkedAt},
			want:    domain.Arrow{Namespace: ns, StarsCheckedAt: checkedAt},
		},
		{
			name:    "the row is gone",
			command: commands.RecordStars{Namespace: ns, Stars: new(120), CheckedAt: checkedAt},
			wantErr: asynxModels.ErrValidation,
		},
		{
			name:    "the row was checked later than this",
			current: &domain.Arrow{Namespace: ns, Stars: new(130), StarsCheckedAt: checkedAt.Add(time.Second)},
			command: commands.RecordStars{Namespace: ns, Stars: new(120), CheckedAt: checkedAt},
			wantErr: asynxModels.ErrValidation,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.command.Validate(tc.current)

			require.ErrorIs(t, err, tc.wantErr)
			if tc.wantErr == nil {
				assert.Equal(t, tc.want, tc.command.EmitEvent(tc.current))
			}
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
