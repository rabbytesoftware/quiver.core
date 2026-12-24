package daemon

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

func TestStillStarting_Hear_SaysItOnceAndOnlyWhenItLasts(
	t *testing.T,
) {
	waits := &client.StartingError{Reason: "wait"}
	tests := map[string]struct {
		from    time.Time
		answers []error
		want    []string
	}{
		"it lasts":                 {answers: []error{waits, waits}, want: []string{"Core is still starting: wait"}},
		"it is over soon":          {from: time.Now().Add(time.Hour), answers: []error{waits, waits}},
		"it is ready":              {answers: []error{nil}},
		"it answers another thing": {answers: []error{errors.New("refused")}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			var said []string
			still := &stillStarting{from: tc.from, say: func(line string) { said = append(said, line) }}

			for _, answer := range tc.answers {
				still.hear(answer)
			}

			assert.Equal(t, tc.want, said)
		})
	}
	(&stillStarting{}).hear(waits)
}
