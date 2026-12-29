package commands_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestAdvanceArrow_EmitEvent_InstalledAt(
	t *testing.T,
) {
	before, now := time.Unix(1, 0), time.Unix(2, 0)
	current := &domain.Arrow{InstalledAt: before}

	assert.Equal(t, before, commands.AdvanceArrow{}.EmitEvent(current).InstalledAt)
	assert.Equal(t, now, commands.AdvanceArrow{InstalledAt: now}.EmitEvent(current).InstalledAt)
}
