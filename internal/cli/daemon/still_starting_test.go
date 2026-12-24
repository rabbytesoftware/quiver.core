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
			assert.Equal(t, tc.want, saidAfter(tc.from, tc.answers))
		})
	}
}

func TestStillStarting_Hear_NobodyListens_GoesOn(
	t *testing.T,
) {
	still := &stillStarting{}

	still.hear(&client.StartingError{Reason: "wait"})

	assert.False(t, still.isSaid)
}

func saidAfter(
	from time.Time,
	answers []error,
) (said []string) {
	still := &stillStarting{from: from, say: func(
		line string,
	) {
		said = append(said, line)
	}}
	for _, answer := range answers {
		still.hear(answer)
	}
	return said
}
