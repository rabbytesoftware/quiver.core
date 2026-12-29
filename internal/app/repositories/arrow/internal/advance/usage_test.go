package advance_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestAdvance_AnUpdateSavesWhatTheFolderTakes(
	t *testing.T,
) {
	before := diskusage.Usage{Bytes: 1, Files: 1}
	after := diskusage.Usage{Bytes: 10, Files: 2}
	testCases := []struct {
		name  string
		err   error
		saved diskusage.Usage
	}{
		{name: "counted", saved: after},
		{name: "a count that fails", err: errors.New("no disk"), saved: before},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax, ns := newTestAsynxArrow(t), stableNs()
			_, err := ax.SendWait(t.Context(), arrowcmds.AddArrow{Namespace: ns, InstalledAt: time.Unix(1, 0), Usage: &before})
			require.NoError(t, err)
			folders := &mocks.Vault{UsageResult: after, UsageErr: tc.err}
			cat := newTestable(&arrowStoreMocks.MockCQRS{}, ax, folders, targetManifold())

			require.NoError(t, cat.Advance(t.Context(), ns, domain.Available{Ref: "v2", Commit: "c2"}))

			row, err := ax.Get(t.Context(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, "v2", row.Resolved.Ref)
			assert.Equal(t, &tc.saved, row.Usage)
			assert.Equal(t, 1, folders.UsageCalls)
		})
	}
}

func TestAdvance_ARowNothingIsInstalledFromIsNotCounted(
	t *testing.T,
) {
	ax, ns, folders := newTestAsynxArrow(t), stableNs(), &mocks.Vault{}
	seedSelectorRow(t, ax, ns, domain.SelectorChannel, domain.Resolved{Ref: "v1", Commit: "c1"})
	cat := newTestable(&arrowStoreMocks.MockCQRS{}, ax, folders, targetManifold())

	require.NoError(t, cat.Advance(t.Context(), ns, domain.Available{Ref: "v2", Commit: "c2"}))

	assert.Zero(t, folders.UsageCalls)
}
