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
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

var (
	checkedAt = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	measured  = diskusage.Usage{Bytes: 412345678, Files: 1204, MeasuredAt: checkedAt}
)

func TestRecordUsage_ReplacesTheUsage(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		before *diskusage.Usage
	}{
		{name: "never measured"},
		{name: "more bytes in as many files", before: &diskusage.Usage{Bytes: 1, Files: 1204, MeasuredAt: checkedAt.Add(-time.Hour)}},
		{name: "as many bytes in more files", before: &diskusage.Usage{Bytes: 412345678, Files: 1, MeasuredAt: checkedAt.Add(-time.Hour)}},
		{name: "the same size, counted later", before: &diskusage.Usage{Bytes: 412345678, Files: 1204, MeasuredAt: checkedAt.Add(-time.Hour)}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			current := domain.Arrow{Namespace: testNs(), UserInstalled: true, InstalledAt: checkedAt, Usage: tc.before}
			command := commands.RecordUsage{Namespace: testNs(), Usage: measured}

			require.NoError(t, command.Validate(&current))
			assert.Equal(t, domain.Arrow{
				Namespace: testNs(), UserInstalled: true, InstalledAt: checkedAt, Usage: &measured,
			}, command.EmitEvent(&current))
		})
	}
}

func TestRecordUsage_IsRefused(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		current *domain.Arrow
	}{
		{name: "the row is gone"},
		{name: "nothing is installed any more", current: &domain.Arrow{}},
		{
			name: "it was measured at the same moment",
			current: &domain.Arrow{InstalledAt: checkedAt, Usage: &diskusage.Usage{
				Bytes: 1, Files: 1, MeasuredAt: checkedAt,
			}},
		},
		{
			name: "it was measured later than this",
			current: &domain.Arrow{InstalledAt: checkedAt, Usage: &diskusage.Usage{
				Bytes: 1, Files: 1, MeasuredAt: checkedAt.Add(time.Second),
			}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			command := commands.RecordUsage{Namespace: testNs(), Usage: measured}

			require.ErrorIs(t, command.Validate(tc.current), asynxModels.ErrValidation)
		})
	}
}

func TestRecordUsage_CommandContract(
	t *testing.T,
) {
	command := commands.RecordUsage{Namespace: testNs()}

	assert.Equal(t, "github.com/user/repo@v1.0.0", command.AggregateID())
	assert.Equal(t, "arrow.measured.github.com/user/repo@v1.0.0", command.EventName())
	assert.True(t, command.ShouldSnapshot())
}

func TestUsage_OnlyAnUninstallForgetsIt(
	t *testing.T,
) {
	ns := testNs()
	testCases := []struct {
		name    string
		command asynxModels.Command[domain.Arrow]
		want    *diskusage.Usage
	}{
		{name: "user installed", command: commands.SetUserInstalled{Namespace: ns}, want: &measured},
		{name: "installed again", command: commands.MarkInstalled{Namespace: ns, InstalledAt: checkedAt}, want: &measured},
		{name: "last used", command: commands.MarkLastUsed{Namespace: ns, LastUsedAt: checkedAt}, want: &measured},
		{name: "available", command: commands.RecordAvailable{Namespace: ns}, want: &measured},
		{name: "manifest refreshed", command: commands.RefreshManifest{Namespace: ns}, want: &measured},
		{name: "advanced", command: commands.AdvanceArrow{Namespace: ns, Resolved: domain.Resolved{Ref: "v2"}}, want: &measured},
		{name: "uninstalled", command: commands.MarkUninstalled{Namespace: ns}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := buildAsynx(t)
			_, err := ax.SendWait(context.Background(), commands.AddArrow{Namespace: ns})
			require.NoError(t, err)
			_, err = ax.SendWait(context.Background(), commands.MarkInstalled{Namespace: ns, InstalledAt: checkedAt})
			require.NoError(t, err)
			_, err = ax.SendWait(context.Background(), commands.RecordUsage{Namespace: ns, Usage: measured})
			require.NoError(t, err)

			_, err = ax.SendWait(context.Background(), tc.command)
			require.NoError(t, err)

			got, err := ax.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Usage)
		})
	}
}
