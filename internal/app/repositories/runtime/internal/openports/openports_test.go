package openports_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/openports"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func server() (domain.Arrow, domain.Target) {
	naming := func(port string) step.StepList {
		return step.StepList{step.NewRunStep("use", "./use ${"+port+"}", false, "", true)}
	}
	arrow := domain.Arrow{Netbridge: []netbridge.PortDef{{Name: "GAME_PORT"}, {Name: "ADMIN_PORT"}, {Name: "BACKUP_PORT"}}}
	return arrow, domain.Target{
		Lifecycle: domain.TargetLifecycle{
			Install: naming("GAME_PORT"), Update: naming("GAME_PORT"), Execute: naming("GAME_PORT"),
			Stop: naming("ADMIN_PORT"), Uninstall: naming("ADMIN_PORT"),
		},
		Methods: map[string]domain.Method{"backup": {Steps: naming("BACKUP_PORT")}, "check": {}},
	}
}

func TestOpenPorts(
	t *testing.T,
) {
	testCases := []struct {
		method string
		want   []string
	}{
		{method: domain.MethodInstall},
		{method: domain.MethodUpdate},
		{method: domain.MethodExecute, want: []string{"GAME_PORT", "ADMIN_PORT"}},
		{method: domain.MethodStop},
		{method: domain.MethodUninstall},
		{method: "backup", want: []string{"BACKUP_PORT"}},
		{method: "check"},
	}

	for _, tc := range testCases {
		t.Run(tc.method, func(t *testing.T) {
			arrow, target := server()

			assert.Equal(t, tc.want, openports.OpenPorts(arrow, target, tc.method))
		})
	}
}

func TestNoPorts(
	t *testing.T,
) {
	arrow, target := server()

	assert.Empty(t, openports.NoPorts(arrow, target, domain.MethodExecute))
}
