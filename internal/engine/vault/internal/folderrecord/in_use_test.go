package folderrecord

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWhileInUse(
	t *testing.T,
) {
	busy := errors.New("in use")
	broken := errors.New("broken")
	tests := []struct {
		name      string
		busyTimes int
		then      error
		wantTries int
		want      error
	}{
		{name: "free at once", wantTries: 1},
		{name: "free after a while", busyTimes: 3, wantTries: 4},
		{name: "another failure", busyTimes: 1, then: broken, wantTries: 2, want: broken},
		{name: "never free", busyTimes: attempts + 1, wantTries: attempts, want: busy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tries := 0

			err := whileInUse(func(err error) bool { return errors.Is(err, busy) }, 0, func() error {
				tries++
				if tries <= tt.busyTimes {
					return busy
				}
				return tt.then
			})

			assert.Equal(t, tt.want, err)
			assert.Equal(t, tt.wantTries, tries)
		})
	}
}
