package admission

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRequireNoneStranded(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		change func(family *family)
		takes  string
		want   error
	}{
		{"all still fit", func(*family) {}, acceptedRun, nil},
		{"one that isn't installed is not asked", func(family *family) { family.linked = []domain.Namespace{idle} }, "./other", nil},
		{
			"one that is being installed is asked too",
			func(family *family) {
				family.linked = []domain.Namespace{idle}
				family.states[idle] = domain.ArrowStateInstalling
			},
			acceptedRun,
			(&apperrors.StrandedError{}).With(idle, notAccepted(0)),
		},
		{
			"one no longer fits",
			func(family *family) { family.rows[skins] = extensionRunning(skins, notAcceptedRun) },
			acceptedRun,
			(&apperrors.StrandedError{}).With(skins, notAccepted(0)),
		},
		{
			"none fits any more",
			func(family *family) {
				family.rows[maps] = extensionRunning(maps, notAcceptedRun)
				family.rows[skins] = extensionRunning(skins, notAcceptedRun)
			},
			acceptedRun,
			(&apperrors.StrandedError{}).With(maps, notAccepted(0)).With(skins, notAccepted(0)),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newAdmissionFamily()
			tc.change(family)
			target := serverTaking(tc.takes, time.Time{})
			target.Namespace = ""

			err := NewStranding(family, family, family, domain.OSLinuxAMD64).RequireNoneStranded(t.Context(), server, &target)

			assert.Equal(t, tc.want, err)
			assert.Empty(t, target.Namespace)
		})
	}
}

func TestRequireNoneStranded_WhatCannotBeReadIsAnError(
	t *testing.T,
) {
	for _, unreadable := range []string{"extensions", "state"} {
		t.Run(unreadable, func(t *testing.T) {
			family := newAdmissionFamily()
			family.errors[unreadable] = assert.AnError
			target := serverTaking(acceptedRun, time.Time{})

			assert.ErrorIs(t, NewStranding(family, family, family, domain.OSLinuxAMD64).RequireNoneStranded(t.Context(), server, &target), assert.AnError)
		})
	}
}
