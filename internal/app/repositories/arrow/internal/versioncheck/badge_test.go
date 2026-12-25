package versioncheck_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	arrowMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/versioncheck"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestBadge_Sync(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		row      domain.Arrow
		readErr  error
		settling bool
		want     []bool
	}{
		{name: "something ahead badges the runtime", row: domain.Arrow{Available: ahead()}, want: []bool{true}},
		{name: "nothing ahead clears the badge", want: []bool{false}},
		{name: "a row that cannot be read leaves it alone", readErr: errors.New("event store down")},
		{name: "an update that settles keeps it", row: domain.Arrow{Available: ahead()}, settling: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var synced []bool
			badge := versioncheck.NewBadge(rowReading(tc.row, tc.readErr), recordSyncs(&synced))
			badge.HoldBadgeWhile(settlesTestNs(tc.settling))

			badge.Sync(context.Background(), testNs())

			assert.Equal(t, tc.want, synced)
		})
	}
}

func rowReading(
	row domain.Arrow,
	err error,
) *arrowMocks.AsynxArrow {
	return &arrowMocks.AsynxArrow{
		GetFn: func(context.Context, string) (domain.Arrow, error) { return row, err },
	}
}

func settlesTestNs(
	settling bool,
) func(domain.Namespace) bool {
	return func(ns domain.Namespace) bool { return settling && ns == testNs() }
}
