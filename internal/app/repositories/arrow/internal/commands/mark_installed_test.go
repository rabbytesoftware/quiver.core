package commands_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMarkInstalled_WhatWasMarkedBeforeWasBrought(
	t *testing.T,
) {
	at := time.Unix(1, 0)
	for _, marked := range []bool{false, true} {
		installed := commands.MarkInstalled{Namespace: testNs(), InstalledAt: at}.EmitEvent(&domain.Arrow{Namespace: testNs(), Dropped: marked})

		assert.Equal(t, domain.Arrow{Namespace: testNs(), InstalledAt: at, Dropped: marked, Brought: marked}, installed)
	}
}
