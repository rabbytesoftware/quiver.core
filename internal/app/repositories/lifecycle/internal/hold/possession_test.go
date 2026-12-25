package hold

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPossession(
	t *testing.T,
) {
	tests := []struct {
		name       string
		possession possession
		isTaken    bool
		isShut     bool
		isClosed   bool
		text       string
	}{
		{"nobody has it", free, false, false, false, "switching to another version"},
		{"a switch waits for who is inside", awaited, true, false, false, "switching to another version"},
		{"a switch works on it", closed, true, true, true, "switching to another version"},
		{"a switch waits for its app", lent, true, true, false, "waiting for its app to be closed, to switch to another version"},
		{"a switch waits for the app of the other name", kept, true, true, true, "waiting for its app to be closed, to switch to another version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.isTaken, tt.possession.isTaken())
			assert.Equal(t, tt.isShut, tt.possession.isShut())
			assert.Equal(t, tt.text, tt.possession.String())
			assert.Equal(t, tt.isClosed, tt.possession.isClosed())
		})
	}
}
