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

var measured = diskusage.Usage{Bytes: 412345678, Files: 1204, MeasuredAt: checkedAt}

func TestUsage_IsSavedWithWhatPutItThere(
	t *testing.T,
) {
	before := &diskusage.Usage{Bytes: 1, Files: 1, MeasuredAt: checkedAt.Add(-time.Hour)}
	installed := &domain.Arrow{InstalledAt: checkedAt, Usage: before}
	testCases := []struct {
		name    string
		command asynxModels.Command[domain.Arrow]
		current *domain.Arrow
		want    *diskusage.Usage
	}{
		{"an install", commands.MarkInstalled{InstalledAt: checkedAt, Usage: &measured}, &domain.Arrow{}, &measured},
		{"another install", commands.MarkInstalled{InstalledAt: checkedAt, Usage: &measured}, installed, &measured},
		{"an install that could not be counted", commands.MarkInstalled{InstalledAt: checkedAt}, &domain.Arrow{}, nil},
		{"an update", commands.AdvanceArrow{Usage: &measured}, installed, &measured},
		{"an update that could not be counted", commands.AdvanceArrow{}, installed, before},
		{"an adoption onto a row", commands.AdvanceArrow{InstalledAt: checkedAt, Usage: &measured}, &domain.Arrow{}, &measured},
		{"an advance of a row nothing is installed from", commands.AdvanceArrow{Usage: &measured}, &domain.Arrow{}, nil},
		{"an adoption that creates the row", commands.AddArrow{InstalledAt: checkedAt, Usage: &measured}, nil, &measured},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.command.EmitEvent(tc.current).Usage)
		})
	}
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
			_, err = ax.SendWait(context.Background(), commands.MarkInstalled{Namespace: ns, InstalledAt: checkedAt, Usage: &measured})
			require.NoError(t, err)

			_, err = ax.SendWait(context.Background(), tc.command)
			require.NoError(t, err)

			got, err := ax.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Usage)
		})
	}
}
