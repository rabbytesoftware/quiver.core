package methodports_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/methodports"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const customMethod = "tunnel"

func port(
	name string,
) netbridge.PortDef {
	return netbridge.PortDef{Name: name, Protocol: netbridge.ProtocolTCP, Default: 9000}
}

func runs(
	command string,
) step.StepList {
	return step.StepList{step.NewRunStep("run", command, false, "1m", true)}
}

func portsByMethod(
	arrow domain.Arrow,
	target domain.Target,
) map[string][]netbridge.PortDef {
	byMethod := make(map[string][]netbridge.PortDef)
	for _, method := range []string{
		domain.MethodInstall,
		domain.MethodUpdate,
		domain.MethodExecute,
		domain.MethodStop,
		domain.MethodUninstall,
		customMethod,
	} {
		ports := methodports.MethodPorts(arrow, target, method)
		if len(ports) > 0 {
			byMethod[method] = ports
		}
	}
	return byMethod
}

func TestMethodPorts(
	t *testing.T,
) {
	otherPlatform := step.NewRunStep("run", "tunnel", false, "1m", true)
	otherPlatform.Command.OSArch = map[string]string{"windows/amd64": "tunnel.exe ${GAME_PORT}"}
	game := []netbridge.PortDef{port("GAME_PORT")}

	tests := []struct {
		name   string
		ports  []netbridge.PortDef
		target domain.Target
		want   map[string][]netbridge.PortDef
	}{
		{
			name:  "a port nobody names",
			ports: game,
			want:  map[string][]netbridge.PortDef{domain.MethodExecute: game},
		},
		{
			name:   "a port named in the default of another name",
			ports:  game,
			target: domain.Target{Lifecycle: domain.TargetLifecycle{Install: runs("configure ${OVERRIDE:-${GAME_PORT}}")}},
			want:   map[string][]netbridge.PortDef{domain.MethodInstall: game, domain.MethodUpdate: game, domain.MethodExecute: game},
		},
		{
			name:   "a port named only in install",
			ports:  game,
			target: domain.Target{Lifecycle: domain.TargetLifecycle{Install: runs("configure ${GAME_PORT}")}},
			want: map[string][]netbridge.PortDef{
				domain.MethodInstall: game,
				domain.MethodUpdate:  game,
				domain.MethodExecute: game,
			},
		},
		{
			name:  "a port named in install and in a custom method",
			ports: game,
			target: domain.Target{
				Lifecycle: domain.TargetLifecycle{Install: runs("configure ${GAME_PORT}")},
				Methods:   map[string]domain.Method{customMethod: {Steps: runs("tunnel ${GAME_PORT}")}},
			},
			want: map[string][]netbridge.PortDef{
				domain.MethodInstall: game,
				domain.MethodUpdate:  game,
				domain.MethodExecute: game,
				customMethod:         game,
			},
		},
		{
			name:   "a port named only in a custom method",
			ports:  game,
			target: domain.Target{Methods: map[string]domain.Method{customMethod: {Steps: runs("tunnel ${GAME_PORT}")}}},
			want:   map[string][]netbridge.PortDef{customMethod: game},
		},
		{
			name:   "a port named in the text for another platform",
			ports:  game,
			target: domain.Target{Methods: map[string]domain.Method{customMethod: {Steps: step.StepList{otherPlatform}}}},
			want:   map[string][]netbridge.PortDef{customMethod: game},
		},
		{
			name:  "an update with steps of its own",
			ports: []netbridge.PortDef{port("GAME_PORT"), port("ADMIN_PORT")},
			target: domain.Target{Lifecycle: domain.TargetLifecycle{
				Install: runs("configure ${GAME_PORT}"),
				Update:  runs("configure ${ADMIN_PORT}"),
			}},
			want: map[string][]netbridge.PortDef{
				domain.MethodInstall: {port("GAME_PORT")},
				domain.MethodUpdate:  {port("ADMIN_PORT")},
				domain.MethodExecute: {port("GAME_PORT"), port("ADMIN_PORT")},
			},
		},
		{
			name:  "ports named in stop and uninstall",
			ports: []netbridge.PortDef{port("GAME_PORT"), port("ADMIN_PORT")},
			target: domain.Target{Lifecycle: domain.TargetLifecycle{
				Stop:      runs("quit ${ADMIN_PORT}"),
				Uninstall: runs("forget ${GAME_PORT}"),
			}},
			want: map[string][]netbridge.PortDef{
				domain.MethodStop:      {port("ADMIN_PORT")},
				domain.MethodUninstall: {port("GAME_PORT")},
				domain.MethodExecute:   {port("GAME_PORT"), port("ADMIN_PORT")},
			},
		},
		{
			name:   "a name that isn't a declared port",
			target: domain.Target{Lifecycle: domain.TargetLifecycle{Install: runs("cd ${WORKDIR}")}},
			want:   map[string][]netbridge.PortDef{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, portsByMethod(domain.Arrow{Netbridge: tt.ports}, tt.target))
		})
	}
}
