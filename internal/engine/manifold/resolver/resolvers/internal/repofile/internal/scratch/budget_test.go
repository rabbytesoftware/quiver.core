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
			b := &budget{limit: 10, ended: func() error { return tc.ended }}

			var err error
			for _, bytes := range tc.spend {
				err = b.spend(bytes)
			}

			assert.ErrorIs(t, err, tc.want)
		})
	}
}
