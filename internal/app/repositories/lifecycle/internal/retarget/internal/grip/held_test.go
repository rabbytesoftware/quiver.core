package grip

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHeld_Release_LetsGoWhatIsHeld(
	t *testing.T,
) {
	released := []string{}
	from := func() { released = append(released, "from") }
	to := func() { released = append(released, "to") }
	tests := []struct {
		name string
		held held
		want []string
	}{
		{"nothing", held{}, []string{}},
		{"the new name, the old one is lent", held{to: to}, []string{"to"}},
		{"both", held{from: from, to: to}, []string{"from", "to"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			released = []string{}

			tt.held.release()

			assert.Equal(t, tt.want, released)
		})
	}
}
