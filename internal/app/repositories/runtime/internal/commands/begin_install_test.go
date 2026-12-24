package commands_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestBeginInstall_WithARunBeside_CarriesItAndForgetsTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateAbsent, "")

	assertCarriesTheRunBeside(t, row, commands.BeginInstall{Namespace: testNs()}, nil)
}
