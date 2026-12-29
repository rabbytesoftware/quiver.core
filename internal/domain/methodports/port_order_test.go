package methodports_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/methodports"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestPortOrder(
	t *testing.T,
) {
	target := domain.Target{
		Lifecycle: domain.TargetLifecycle{Install: runs("write ${GAME_PORT}"), Execute: runs("serve"), Stop: runs("stop"), Uninstall: runs("forget ${GAME_PORT}")},
		Methods:   map[string]domain.Method{customMethod: {Steps: runs("send ${BACKUP_PORT}")}},
	}
	arrow := domain.Arrow{Netbridge: []netbridge.PortDef{port("GAME_PORT"), port("BACKUP_PORT")}}
	running := func(method string, ports ...string) *domainRuntime.Execution {
		return &domainRuntime.Execution{Method: method, Ports: ports}
	}
	testCases := []struct {
		name    string
		method  string
		runtime domainRuntime.ArrowRuntime
		want    netbridge.PortOrder
	}{
		{name: "never installed", method: domain.MethodInstall, want: netbridge.PortOrder{Needed: []string{"GAME_PORT"}}},
		{name: "not running", method: domain.MethodExecute, runtime: domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, want: netbridge.PortOrder{Needed: []string{"GAME_PORT"}}},
		{name: "a new version is there", method: customMethod, runtime: domainRuntime.ArrowRuntime{State: domain.ArrowStateOutdated}, want: netbridge.PortOrder{Needed: []string{"BACKUP_PORT"}}},
		{
			name: "beside the program", method: customMethod, runtime: domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning, Execution: running(domain.MethodExecute)},
			want: netbridge.PortOrder{Needed: []string{"BACKUP_PORT"}, InUse: []string{"GAME_PORT", "GAME_PORT"}, IsRunning: true},
		},
		{
			name: "beside a program that survived Core", method: customMethod, runtime: domainRuntime.ArrowRuntime{State: domain.ArrowStateDetached},
			want: netbridge.PortOrder{Needed: []string{"BACKUP_PORT"}, InUse: []string{"GAME_PORT"}, IsRunning: true},
		},
		{
			name: "again in the run that has it", method: customMethod, runtime: domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning, Execution: running(customMethod)},
			want: netbridge.PortOrder{Needed: []string{"BACKUP_PORT"}, InUse: []string{"GAME_PORT", "BACKUP_PORT"}, IsRunning: true},
		},
		{
			name: "the manifest changed under a running arrow", method: customMethod, runtime: domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning, Execution: running("gone", "BACKUP_PORT")},
			want: netbridge.PortOrder{Needed: []string{"BACKUP_PORT"}, InUse: []string{"GAME_PORT", "BACKUP_PORT"}, IsRunning: true},
		},
		{
			name: "while it stops", method: domain.MethodStop, runtime: domainRuntime.ArrowRuntime{State: domain.ArrowStateStopping},
			want: netbridge.PortOrder{InUse: []string{"GAME_PORT", "BACKUP_PORT"}, IsRunning: true},
		},
		{
			name: "when it is uninstalled", method: domain.MethodUninstall, runtime: domainRuntime.ArrowRuntime{State: domain.ArrowStateReady},
			want: netbridge.PortOrder{Needed: []string{"GAME_PORT"}, InUse: []string{"GAME_PORT", "BACKUP_PORT"}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tc.want.Declared = arrow.Netbridge

			assert.Equal(t, tc.want, methodports.PortOrder(arrow, target, tc.method, tc.runtime))
		})
	}
}
