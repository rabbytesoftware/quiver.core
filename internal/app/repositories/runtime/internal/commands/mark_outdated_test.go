package commands_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMarkOutdated_WithARunBeside_CarriesItAndTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")

	assertCarriesTheRunBeside(t, row, commands.MarkOutdated{Namespace: testNs()}, heldProcess())
}
