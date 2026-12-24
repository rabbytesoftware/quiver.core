package methodlist_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/methodlist"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const game = domain.Namespace("github.com/acme/game@stable")

func opensGamePort(
	_ domain.Arrow,
	_ domain.Target,
	method string,
) []string {
	if method == domain.MethodExecute {
		return []string{"GAME_PORT"}
	}
	return nil
}

func TestMethodList(
	t *testing.T,
) {
	steps := step.StepList{step.NewRunStep("run", "true", false, "", true)}
	custom := func(names ...string) map[string]domain.Method {
		methods := map[string]domain.Method{"empty": {}}
		for _, name := range names {
			methods[name] = domain.Method{Steps: steps}
		}
		return methods
	}
	asked := consent.For([]consent.Permission{{
		Type: consent.PermissionTypeInternet, Arrow: game.String(), Ports: []string{"GAME_PORT"},
	}})
	testCases := []struct {
		name    string
		targets map[domain.OS]domain.Target
		want    []domain.MethodEntry
	}{
		{name: "an arrow for another platform", targets: map[domain.OS]domain.Target{domain.OSWindowsAMD64: {}}},
		{
			name:    "an arrow that has nothing to run",
			targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}},
			want:    []domain.MethodEntry{{Name: "_install"}, {Name: "_update"}, {Name: "_uninstall"}},
		},
		{
			name: "every method, the custom ones as the manifest has them",
			targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {
				Lifecycle:   domain.TargetLifecycle{Execute: steps},
				Methods:     map[string]domain.Method{"seed": {Steps: steps}, "backup": {Steps: steps, AvailableIn: []domain.ArrowState{domain.ArrowStateRunning}}},
				MethodOrder: []string{"seed", "backup"},
			}},
			want: []domain.MethodEntry{
				{Name: "_install"},
				{Name: "_update"},
				{Name: "_execute", Consent: asked},
				{Name: "_stop"},
				{Name: "_uninstall"},
				{Name: "seed"},
				{Name: "backup", AvailableIn: []domain.ArrowState{domain.ArrowStateRunning}},
			},
		},
		{
			name: "a manifest an earlier version stored without its order",
			targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {
				Methods: custom("seed", "backup", "check"), MethodOrder: []string{"seed", "gone", "empty"},
			}},
			want: []domain.MethodEntry{
				{Name: "_install"},
				{Name: "_update"},
				{Name: "_stop"},
				{Name: "_uninstall"},
				{Name: "seed"},
				{Name: "backup"},
				{Name: "check"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := domain.Arrow{Namespace: game, Targets: tc.targets}

			assert.Equal(t, tc.want, methodlist.MethodList(arrow, domain.OSLinuxAMD64, opensGamePort))
		})
	}
}
