package assembler

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestRun_Leaves(
	t *testing.T,
) {
	testCases := map[string]bool{
		domain.MethodInstall:   false,
		domain.MethodUpdate:    false,
		domain.MethodExecute:   false,
		"backup":               false,
		domain.MethodStop:      true,
		domain.MethodUninstall: true,
	}
	for method, want := range testCases {
		t.Run(method, func(t *testing.T) {
			assert.Equal(t, want, run{method: method}.leaves())
		})
	}
}

func TestRun_WrittenLeavesOutWhatCoreAdds(
	t *testing.T,
) {
	start := domainStep.NewRunStep("start", "./start", false, "", true)
	steps := []domainStep.Step{domainStep.NewDependenciesStep("Resolve dependencies"), start}

	assert.Equal(t, []domainStep.Step{start}, run{steps: steps}.written())
	assert.Len(t, steps, 2)
}

func TestRun_Knows(
	t *testing.T,
) {
	requested := run{
		arrow: &domain.Arrow{Netbridge: []netbridge.PortDef{{Name: "GAME_PORT"}}},
		target: domain.Target{
			Tools:    []domain.DependencyEdge{{Namespace: libraryRow}},
			Services: []domain.DependencyEdge{{Namespace: "my-host.com:8443/acme/base@stable"}},
		},
	}
	testCases := map[string]bool{
		"REF":                            true,
		"ARROW_APP":                      true,
		"GAME_PORT":                      true,
		libraryTool:                      true,
		"my-host.com:8443/acme/base.BIN": true,
		"HOME":                           false,
		"REF:-x":                         false,
		"DIR:-/usr/share/x.y":            false,
		"DIR-/usr/share/x.y":             false,
		"DIR-./etc/app.conf":             false,
		"CONF-a.b/c/d.e":                 false,
		"github.com/acme/other.BIN":      false,
		"FILE%.*":                        false,
		"":                               false,
	}
	for name, want := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, want, requested.knows(name))
		})
	}
}
