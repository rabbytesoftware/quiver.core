package scratch

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBudget_Spend(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		ended error
		spend []int
		want  error
	}{
		{name: "up to the limit", spend: []int{4, 6}},
		{name: "over the limit", spend: []int{4, 7}, want: ErrFull},
		{name: "nobody waits any more", ended: context.Canceled, spend: []int{1}, want: context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			b := &budget{limit: 10, ended: answering(tc.ended)}

			assert.ErrorIs(t, spendAll(b, tc.spend), tc.want)
		})
	}
}

func answering(
	err error,
) func() error {
	return func() error { return err }
}

func spendAll(
	b *budget,
	amounts []int,
) error {
	var err error
	for _, bytes := range amounts {
		err = b.spend(bytes)
	}
	return err
}
