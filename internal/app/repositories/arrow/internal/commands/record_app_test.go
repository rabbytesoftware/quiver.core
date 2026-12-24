package commands_test

import (
	"testing"
	"time"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func TestRecordApp_ReplacesOnlyWhetherAnAppWasPlaced(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		before *bool
		placed *bool
	}{
		{name: "the first answer", placed: new(true)},
		{name: "another answer", before: new(true), placed: new(false)},
		{name: "not known any more", before: new(false)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			current := domain.Arrow{Namespace: testNs(), InstalledAt: checkedAt, AppPlaced: tc.before}
			command := commands.RecordApp{Namespace: testNs(), Placed: tc.placed}

			require.NoError(t, command.Validate(&current))
			assert.Equal(t, domain.Arrow{
				Namespace: testNs(), InstalledAt: checkedAt, AppPlaced: tc.placed,
			}, command.EmitEvent(&current))
		})
	}
}

func TestRecordApp_WithoutARow_IsRefused(
	t *testing.T,
) {
	require.ErrorIs(t, commands.RecordApp{Namespace: testNs()}.Validate(nil), asynxModels.ErrValidation)
}

func TestRecordApp_CommandContract(
	t *testing.T,
) {
	command := commands.RecordApp{Namespace: testNs()}

	assert.Equal(t, "github.com/user/repo@v1.0.0", command.AggregateID())
	assert.Equal(t, "arrow.app_recorded.github.com/user/repo@v1.0.0", command.EventName())
	assert.True(t, command.ShouldSnapshot())
}

func TestCommands_KeepWhetherAnAppWasPlaced(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		command asynxModels.Command[domain.Arrow]
		want    *bool
	}{
		{name: "add", command: commands.AddArrow{AppPlaced: new(false)}, want: new(false)},
		{name: "advance", command: commands.AdvanceArrow{}, want: new(false)},
		{name: "refresh the manifest", command: commands.RefreshManifest{}, want: new(false)},
		{name: "install", command: commands.MarkInstalled{InstalledAt: checkedAt}, want: new(false)},
		{name: "use", command: commands.MarkLastUsed{LastUsedAt: checkedAt}, want: new(false)},
		{name: "record what is ahead", command: commands.RecordAvailable{}, want: new(false)},
		{name: "record the stars", command: commands.RecordStars{CheckedAt: checkedAt.Add(time.Hour)}, want: new(false)},
		{name: "record the usage", command: commands.RecordUsage{Usage: diskusage.Usage{Bytes: 1}}, want: new(false)},
		{name: "install by hand", command: commands.SetUserInstalled{}, want: new(false)},
		{name: "uninstall", command: commands.MarkUninstalled{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			current := domain.Arrow{Namespace: testNs(), InstalledAt: checkedAt, AppPlaced: new(false)}

			assert.Equal(t, tc.want, tc.command.EmitEvent(&current).AppPlaced)
		})
	}
}
