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

func TestArrowRuntimeDTOFrom_WithARunBesideIt(
	t *testing.T,
) {
	d := dto.ArrowRuntimeDTOFrom(domainRuntime.ArrowRuntime{
		State:     domain.ArrowStateRunning,
		Execution: &domainRuntime.Execution{Method: "_execute", Beside: &domainRuntime.Execution{Method: "reload", PID: 42}},
	})

	require.NotNil(t, d.ActiveRun)
	assert.Equal(t, "_execute", d.ActiveRun.Method)
	require.NotNil(t, d.BesideRun)
	assert.Equal(t, "reload", d.BesideRun.Method)
	assert.Equal(t, 42, d.BesideRun.PID)
}
