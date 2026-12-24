package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRecordDetached_WithARunBeside_CarriesItAndTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	assertCarriesTheRunBeside(t, row, commands.RecordDetached{Namespace: testNs()}, heldProcess())
}

func TestRecordDetached_OnlyTheRunHasTheNumber_KeepsIt(
	t *testing.T,
) {
	run := &domainRuntime.Execution{WorkDir: "/arrow", Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 7}}}
	row := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateRunning, Execution: run}

	got := commands.RecordDetached{Namespace: testNs()}.EmitEvent(&row)

	family := run.Family
	family.Own = []string{"/arrow"}
	want := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateDetached, Process: &domainRuntime.Process{Family: family}}
	assert.Equal(t, want, got)
}
