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
		isClosed   bool
	}{
		{"nobody has it", free, false, false},
		{"a switch works on it", closed, true, true},
		{"a switch waits for its app", lent, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.isTaken, tt.possession.isTaken())
			assert.Equal(t, tt.isClosed, tt.possession.isClosed())
		})
	}
}
