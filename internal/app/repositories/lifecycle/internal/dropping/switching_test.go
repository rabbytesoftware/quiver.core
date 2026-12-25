package dropping

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func switchOf(
	retired ...domain.Namespace,
) downloadjob.Job {
	return downloadjob.Job{Namespace: app, SwitchTo: app.WithRef("nightly"), Verb: downloadjob.VerbSwitch, Retired: retired}
}

func TestDroppedBy_ASwitchHoldsItsOwnRowToo(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		target  *domain.Arrow
		refused string
		want    []domain.Namespace
		err     error
	}{
		{"what it retires", &domain.Arrow{}, "", []domain.Namespace{library, app}, nil},
		{"its new version still allows it", naming(library), "", []domain.Namespace{app}, nil},
		{"its new version isn't known", nil, "", []domain.Namespace{app}, nil},
		{"the library can't be read", &domain.Arrow{}, "list", []domain.Namespace{app}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.target = tc.target
			now.refused[tc.refused] = assert.AnError

			dropped, err := now.dropping().DroppedBy(t.Context(), switchOf(library, gone))

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, dropped)
		})
	}
}

func TestMakeWay_WhatASwitchRetiresIsMarkedAndGivesItsNamesAway(
	t *testing.T,
) {
	marked, yielded, aside := "dropped "+library.String(), "yield "+library.String(), "yield "+tools.String()
	testCases := []struct {
		name    string
		refused string
		want    []string
		err     error
	}{
		{"all goes well", "", []string{marked, yielded, aside}, nil},
		{"the library can't be read", "list", nil, assert.AnError},
		{"it can't be marked", "dropped", []string{marked}, assert.AnError},
		{"its names can't be moved", "yield", []string{marked, yielded}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.refused[tc.refused] = assert.AnError
			added := []domain.Namespace{tools.WithRef("nightly")}

			err := now.dropping().MakeWay(t.Context(), switchOf(library), domain.Arrow{}, added)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestGiveBack_ASwitchThatFailedLeavesTheNamesAsBefore(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		refused string
		want    []string
		err     error
	}{
		{"all goes well", "", []string{"regain " + library.String(), "needed " + library.String(), "regain " + tools.String()}, nil},
		{"its row can't be read", "get", nil, assert.AnError},
		{"the library can't be read", "list", nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.kept = domain.Available{Ref: "none"}
			now.name(app, library, domain.OSLinuxAMD64)
			now.refused[tc.refused] = assert.AnError

			err := now.dropping().GiveBack(t.Context(), app, domain.Arrow{}, []domain.Namespace{tools})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, now.calls)
		})
	}
}
