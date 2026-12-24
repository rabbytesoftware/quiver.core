package commands_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestBeginUninstall_WithARunBeside_CarriesItAndForgetsTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")

	assertCarriesTheRunBeside(t, row, commands.BeginUninstall{Namespace: testNs()}, nil)
}

func TestBeginUninstall_WithARunBeside_IsRefusedAsMethodRunning(
	t *testing.T,
) {
	assertRefusedAsMethodRunning(t, commands.BeginUninstall{})
}
