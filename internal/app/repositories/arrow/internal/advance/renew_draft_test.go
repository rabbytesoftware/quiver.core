package advance_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func draftedBy(
	generator string,
	name string,
) domain.ArrowMeta {
	return domain.ArrowMeta{Name: name, Generator: &domain.ArrowGenerator{Name: generator, Confidence: "high"}}
}

func installedDraft(
	generator string,
	commit string,
) arrowcmds.AddArrow {
	return arrowcmds.AddArrow{
		Namespace:    stableNs(),
		ArrowMeta:    draftedBy(generator, "desktop"),
		SelectorKind: domain.SelectorChannel,
		Resolved:     domain.Resolved{Ref: "v1.0.0", Commit: commit},
	}
}

func renewer(
	rows asynx.Asynx[domain.Arrow],
	asked *[]string,
	meanwhile func(),
) advance.Advancer {
	reader := &mocks.Manifold{ResolveArrowAtCommitFn: func(_ context.Context, ns domain.Namespace, ref, commit string) (*domain.Arrow, []byte, string, error) {
		*asked = append(*asked, ref+" "+commit)
		meanwhile()
		return &domain.Arrow{Namespace: ns, ArrowMeta: draftedBy("fletcher/2", "Zen Browser")}, []byte("raw"), "ARROW.md", nil
	}}
	return advance.New(nil, rows, &mocks.Vault{}, reader, nil, nil)
}

func TestRenewDraft_GivesAnEarlierDraftItsNameAndKeepsWhatIsInstalled(
	t *testing.T,
) {
	rows := newTestAsynxArrow(t)
	_, err := rows.SendWait(context.Background(), installedDraft("fletcher/1", "c100"))
	require.NoError(t, err)
	var asked []string

	require.NoError(t, renewer(rows, &asked, func() {}).RenewDraft(context.Background(), stableNs()))

	row, err := rows.Get(context.Background(), stableNs().String())
	require.NoError(t, err)
	assert.Equal(t, "Zen Browser", row.Name)
	assert.Equal(t, "fletcher/2", row.Generator.Name)
	assert.Equal(t, domain.Resolved{Ref: "v1.0.0", Commit: "c100"}, row.Resolved)
	assert.Equal(t, []string{"v1.0.0 c100"}, asked)
}

func TestRenewDraft_WhatIsLeftAlone(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		row   arrowcmds.AddArrow
		ahead *domain.Available
	}{
		{name: "a draft by the rules of now", row: installedDraft("fletcher/2", "c100")},
		{name: "a row without a commit", row: installedDraft("fletcher/1", "")},
		{name: "a row that was switched and updates to its target", row: switchedDraft()},
		{name: "a row with a release ahead", row: installedDraft("fletcher/1", "c100"), ahead: &domain.Available{Ref: "v2.0.0", Commit: "c200"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := newTestAsynxArrow(t)
			_, err := rows.SendWait(context.Background(), tc.row)
			require.NoError(t, err)
			recordAhead(t, rows, tc.ahead)
			var asked []string

			require.NoError(t, renewer(rows, &asked, func() {}).RenewDraft(context.Background(), stableNs()))

			assert.Empty(t, asked)
		})
	}
}

func switchedDraft() arrowcmds.AddArrow {
	row := installedDraft("fletcher/1", "c100")
	row.Available, row.Replaces = &domain.Available{Ref: "v2.0.0", Commit: "c200"}, true
	return row
}

func recordAhead(
	t *testing.T,
	rows asynx.Asynx[domain.Arrow],
	ahead *domain.Available,
) {
	t.Helper()
	if ahead == nil {
		return
	}
	_, err := rows.SendWait(context.Background(), arrowcmds.RecordAvailable{Namespace: stableNs(), Available: ahead, JudgedResolved: domain.Resolved{Ref: "v1.0.0", Commit: "c100"}})
	require.NoError(t, err)
}

func TestRenewDraft_AnUpdateThatBeganMeanwhile_KeepsItsManifest(
	t *testing.T,
) {
	rows := newTestAsynxArrow(t)
	_, err := rows.SendWait(context.Background(), installedDraft("fletcher/1", "c100"))
	require.NoError(t, err)
	var asked []string
	update := func() {
		recordAhead(t, rows, &domain.Available{Ref: "v2.0.0", Commit: "c200"})
		_, err := rows.SendWait(context.Background(), arrowcmds.RefreshManifest{Namespace: stableNs(), ArrowMeta: draftedBy("fletcher/2", "The target")})
		require.NoError(t, err)
	}

	err = renewer(rows, &asked, update).RenewDraft(context.Background(), stableNs())

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	row, err := rows.Get(context.Background(), stableNs().String())
	require.NoError(t, err)
	assert.Equal(t, "The target", row.Name)
}

func TestRenewDraft_NoRow(
	t *testing.T,
) {
	var asked []string

	err := renewer(newTestAsynxArrow(t), &asked, func() {}).RenewDraft(context.Background(), stableNs())

	require.ErrorIs(t, err, apperrors.ErrNotFound)
}
