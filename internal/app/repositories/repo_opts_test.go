package repositories

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestResolveOpts(
	t *testing.T,
) {
	last := 2 * time.Hour
	testCases := []struct {
		name string
		opts []Option
		want repoOpts
	}{
		{name: "nothing given leaves the interval to the settings", want: repoOpts{}},
		{
			name: "the last option wins",
			opts: []Option{WithVersionCheckInterval(time.Hour), WithVersionCheckInterval(last)},
			want: repoOpts{versionCheckInterval: &last},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, resolveOpts(tc.opts))
		})
	}
}
