package commands_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestBeginUpdate_WithARunBeside_CarriesItAndForgetsTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")

	assertCarriesTheRunBeside(t, row, commands.BeginUpdate{Namespace: testNs()}, nil)
}

func TestBeginUpdate_WithARunBeside_IsRefusedAsMethodRunning(
	t *testing.T,
) {
	assertRefusedAsMethodRunning(t, commands.BeginUpdate{})
}
