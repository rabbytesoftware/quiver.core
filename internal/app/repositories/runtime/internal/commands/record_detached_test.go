package commands_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRecordDetached_WithARunBeside_CarriesItAndTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	assertCarriesTheRunBeside(t, row, commands.RecordDetached{Namespace: testNs()}, heldProcess())
}
