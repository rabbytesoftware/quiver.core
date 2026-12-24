package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func TestRefreshManifest_EmitEvent_KeepsTheWholeManifest(
	t *testing.T,
) {
	ns := testNs()
	extends := &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}
	extensions := []domain.ExtensionType{{Key: "skin", Label: "Skin", Plural: "Skins"}}
	command := commands.RefreshManifest{
		Namespace:  ns,
		ArrowMeta:  domain.ArrowMeta{Name: "Jira"},
		Variables:  []domain.Variable{{Name: "TOKEN"}},
		Netbridge:  []netbridge.PortDef{{Name: "PORT"}},
		Targets:    map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}},
		Extends:    extends,
		Extensions: extensions,
		Readme:     "Read me",
	}
	current := &domain.Arrow{Namespace: ns, UserInstalled: true}

	require.NoError(t, command.Validate(current))
	got := command.EmitEvent(current)

	assert.Equal(t, domain.Arrow{
		UserInstalled: true,
		Namespace:     ns,
		ArrowMeta:     domain.ArrowMeta{Name: "Jira"},
		Variables:     []domain.Variable{{Name: "TOKEN"}},
		Netbridge:     []netbridge.PortDef{{Name: "PORT"}},
		Targets:       map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}},
		Extends:       extends,
		Extensions:    extensions,
		Readme:        "Read me",
	}, got)
}
