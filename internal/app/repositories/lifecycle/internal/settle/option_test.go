package settle

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNew_CommitTimeout(
	t *testing.T,
) {
	tests := []struct {
		name string
		opts []Option
		want time.Duration
	}{
		{name: "none given", want: commitTimeout},
		{name: "one given", opts: []Option{WithCommitTimeout(time.Hour)}, want: time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, isSettler := New(nil, nil, nil, nil, nil, nil, tt.opts...).(*settler)

			assert.True(t, isSettler)
			assert.Equal(t, tt.want, s.commitTimeout)
		})
	}
}
