package forgotten_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/forgotten"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	game  = domain.Namespace("github.com/acme/game@stable")
	other = domain.Namespace("github.com/acme/other@stable")
)

func TestForgotten_TellsWhoeverWaitsForThatRow(
	t *testing.T,
) {
	rows := forgotten.New()
	first, second, unrelated := rows.Of(game), rows.Of(game), rows.Of(other)

	rows.Tell(game)
	rows.Tell(game)

	<-first
	<-second
	assert.Empty(t, unrelated)
	select {
	case <-unrelated:
		t.Error("another row was forgotten")
	case <-rows.Of(game):
		t.Error("the row that came after it was forgotten too")
	default:
	}
}
