package dto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestArrowRuntimeDTOFrom(t *testing.T) {
	rt := domainRuntime.ArrowRuntime{
		Ref:   "github.com/user/repo",
		State: domain.ArrowStateRunning,
	}
	d := dto.ArrowRuntimeDTOFrom(rt)
	assert.Equal(t, "github.com/user/repo", d.Namespace)
	assert.Equal(t, "running", d.State)
	assert.Nil(t, d.ActiveRun)
	assert.Nil(t, d.LastReturn)
}

func TestArrowRuntimeDTOFrom_WithActiveRun(t *testing.T) {
	rt := domainRuntime.ArrowRuntime{
		Ref:   "github.com/user/repo",
		State: domain.ArrowStateRunning,
		Execution: &domainRuntime.Execution{
			Method:    "run",
			Variables: map[string]string{"KEY": "val"},
		},
	}
	d := dto.ArrowRuntimeDTOFrom(rt)
	require.NotNil(t, d.ActiveRun)
	assert.Equal(t, "run", d.ActiveRun.Method)
}

func TestArrowRuntimeDTOFrom_WithARunBeside(
	t *testing.T,
) {
	beside := domainRuntime.Execution{Method: "backup", Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 4907}}}

	d := dto.ArrowRuntimeDTOFrom(domainRuntime.ArrowRuntime{
		Ref:            "github.com/acme/game@stable",
		State:          domain.ArrowStateRunning,
		SideRun:        &beside,
		LastSideReturn: &domainRuntime.Return{ExecutionID: "one", Method: "backup", Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})

	require.NotNil(t, d.SideRun)
	assert.Equal(t, "backup", d.SideRun.Method)
	assert.Equal(t, 4907, d.SideRun.PID)
	require.NotNil(t, d.LastSideReturn)
	assert.Equal(t, "one", d.LastSideReturn.ExecutionID)
	assert.Equal(t, "success", d.LastSideReturn.Outcome)
}
