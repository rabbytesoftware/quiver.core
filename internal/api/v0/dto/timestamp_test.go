package dto

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestTimestampOf(
	t *testing.T,
) {
	testCases := []struct {
		name string
		at   time.Time
		want string
	}{
		{name: "never"},
		{name: "a moment", at: time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC), want: "2026-12-23T14:05:00Z"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, timestampOf(tc.at))
		})
	}
}
