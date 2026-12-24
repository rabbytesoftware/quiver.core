package extension_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/extension"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const crowbar = domain.Namespace("github.com/char2cs/crowbar")

func themeThatRuns(
	parent domain.Namespace,
	command string,
) *domain.Arrow {
	return &domain.Arrow{
		Extends: &domain.Extends{Arrow: parent, Type: "theme"},
		Targets: map[domain.OS]domain.Target{domain.CurrentOS(): {
			Lifecycle: domain.TargetLifecycle{Install: step.StepList{step.NewRunStep("", command, false, "", true)}},
		}},
	}
}

func TestAcceptedRows(
	t *testing.T,
) {
	accepting := domain.Arrow{Namespace: crowbar + "@stable", Extensions: []domain.ExtensionType{{
		Key: "theme", Rules: map[string]domain.StepRule{"install": {Run: []string{"add *"}}},
	}}}
	fits := vault.IndexRow{Namespace: "github.com/acme/fits", Ref: "v1"}
	rows := []vault.IndexRow{
		{Namespace: "github.com/acme/refused", Ref: "v1"},
		fits,
		{Namespace: "github.com/acme/fits", Ref: "v0"},
		{Namespace: "github.com/acme/forked", Ref: "v1"},
		{Namespace: "github.com/acme/evicted", Ref: "v1"},
	}
	held := map[domain.Namespace]*domain.Arrow{
		"github.com/acme/refused@v1": themeThatRuns(crowbar, "id"),
		"github.com/acme/fits@v1":    themeThatRuns(crowbar, "add x"),
		"github.com/acme/fits@v0":    themeThatRuns(crowbar, "id"),
		"github.com/acme/forked@v1":  themeThatRuns("github.com/fork/crowbar", "add x"),
	}
	testCases := []struct {
		name    string
		parents []domain.Arrow
		want    []vault.IndexRow
	}{
		{name: "the versions that fit", parents: []domain.Arrow{accepting}, want: []vault.IndexRow{fits}},
		{name: "a parent this machine does not know accepts nothing", want: []vault.IndexRow{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, extension.AcceptedRows(t.Context(), kept(held), tc.parents, rows))
		})
	}
}
