package turn

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTurn_GoesWithTheLastWhoSharesIt(
	t *testing.T,
) {
	turns := New()
	first := turns.share("a")
	second := turns.share("a")
	assert.Equal(t, first, second)

	turns.leave("a")
	assert.Equal(t, map[string]*turn{"a": {held: first, shared: 1}}, turns.turns)
	turns.leave("a")
	assert.Empty(t, turns.turns)
}
