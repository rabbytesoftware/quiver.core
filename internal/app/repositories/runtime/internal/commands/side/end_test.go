package side_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestEnd_ArrowHadStopped_RecordsHowItEnded(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")
	cmd := side.End{Namespace: testNs(), ExecutionID: "side", Outcome: domainRuntime.ExecutionOutcomeCancelled}

	require.NoError(t, cmd.Validate(&row))
	got := cmd.EmitEvent(&row)

	want := row
	want.SideRun = nil
	want.LastSideReturn = &domainRuntime.Return{
		ExecutionID: "side",
		Method:      "backup",
		Outcome:     domainRuntime.ExecutionOutcomeCancelled,
		Steps:       shellSteps(),
	}
	assert.Equal(t, want, got)
	assert.Equal(t, "runtime.side_ended."+testNs().String(), cmd.EventName())
	assert.Equal(t, testNs().String(), cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}
