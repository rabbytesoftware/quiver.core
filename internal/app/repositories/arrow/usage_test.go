package arrow_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	installedNs = domain.Namespace("github.com/u/installed@stable")
	absentNs    = domain.Namespace("github.com/u/absent@stable")
	forgottenNs = domain.Namespace("github.com/u/forgotten@stable")
	unknownNs   = domain.Namespace("github.com/u/unknown@stable")
)

func naming(
	_ context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	if ns == unknownNs {
		return "", apperrors.ErrNotFound
	}
	return ns.WithRef("stable"), nil
}

func TestMeasureUsage_AsksTheVaultAndStoresNothing(
	t *testing.T,
) {
	now := time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC)
	want := diskusage.Usage{Bytes: 10, Files: 1, MeasuredAt: now}
	noDisk := errors.New("no disk")
	testCases := []struct {
		name  string
		ns    domain.Namespace
		err   error
		want  diskusage.Usage
		asked int
	}{
		{name: "installed", ns: installedNs, want: want, asked: 1},
		{name: "named without a version", ns: installedNs.BareNamespace(), want: want, asked: 1},
		{name: "a folder that can't be counted", ns: installedNs, err: noDisk, asked: 1},
		{name: "nothing is installed", ns: absentNs, err: apperrors.ErrStateViolation},
		{name: "not in the library", ns: unknownNs, err: apperrors.ErrNotFound},
		{name: "forgotten since its name was looked up", ns: forgottenNs, err: apperrors.ErrNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow := asynxHolding(t, []arrowcmds.AddArrow{{Namespace: installedNs, InstalledAt: now}, {Namespace: absentNs}})
			folders := &mocks.Vault{UsageResult: tc.want, UsageErr: tc.err}
			cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{ResolveCataloguedFn: naming}, axArrow, folders, nil)

			got, err := cat.MeasureUsage(t.Context(), tc.ns)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.asked, folders.UsageCalls)
			row, err := axArrow.Get(t.Context(), installedNs.String())
			require.NoError(t, err)
			assert.Nil(t, row.Usage)
		})
	}
}

func TestMeasureUsage_AStoreThatCannotBeRead(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	require.NoError(t, axArrow.Shutdown(t.Context()))
	left, leave := context.WithCancel(t.Context())
	leave()
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{ResolveCataloguedFn: naming}, axArrow, nil, nil)

	_, err := cat.MeasureUsage(left, installedNs)

	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrNotFound)
}

func TestMarkInstalled_SavesWhatTheFolderTakes(
	t *testing.T,
) {
	now := time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC)
	counted := diskusage.Usage{Bytes: 10, Files: 1, MeasuredAt: now}
	testCases := []struct {
		name string
		err  error
		want *diskusage.Usage
	}{
		{name: "counted", want: &counted},
		{name: "a count that fails", err: errors.New("no disk")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow := asynxHolding(t, []arrowcmds.AddArrow{{Namespace: absentNs}})
			folders := &mocks.Vault{UsageResult: counted, UsageErr: tc.err}
			cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, folders, nil)

			require.NoError(t, cat.MarkInstalled(t.Context(), absentNs, now))

			row, err := axArrow.Get(t.Context(), absentNs.String())
			require.NoError(t, err)
			assert.Equal(t, now, row.InstalledAt)
			assert.Equal(t, tc.want, row.Usage)
			assert.Equal(t, 1, folders.UsageCalls)
		})
	}
}
