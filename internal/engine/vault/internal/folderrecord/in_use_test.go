package folderrecord

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

type attemptCalls struct {
	answers []error
	tries   int
}

func (c *attemptCalls) next() error {
	c.tries++
	return c.answers[c.tries-1]
}

func TestWhileInUse(
	t *testing.T,
) {
	busy := errors.New("in use")
	broken := errors.New("broken")
	isBusy := func(err error) bool { return errors.Is(err, busy) }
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
			answers := slices.Repeat([]error{busy}, tt.busyTimes)
			answers = append(answers, tt.then)
			calls := &attemptCalls{answers: answers}

			err := whileInUse(isBusy, 0, calls.next)

			assert.Equal(t, tt.want, err)
			assert.Equal(t, tt.wantTries, calls.tries)
		})
	}
}
