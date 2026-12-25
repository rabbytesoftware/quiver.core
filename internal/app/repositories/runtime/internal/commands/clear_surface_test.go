package commands_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestClearSurface_WithARunBeside_CarriesItAndTheProcess(
	t *testing.T,
) {
	row := withSurface(busyRow(domain.ArrowStateRunning, domain.MethodExecute))

	assertCarriesTheRunBeside(t, row, commands.ClearSurface{Namespace: testNs(), ExecutionID: "main"}, heldProcess())
}
