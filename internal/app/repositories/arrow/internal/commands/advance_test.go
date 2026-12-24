package commands_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func TestAdvanceArrow_EmitEvent_KeepsTheWholeManifest(
	t *testing.T,
) {
	ns := testNs()
	extends := &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}
	extensions := []domain.ExtensionType{{Key: "skin", Label: "Skin", Plural: "Skins"}}
	command := commands.AdvanceArrow{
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

func TestAdvanceArrow_EmitEvent_InstalledAt(
	t *testing.T,
) {
	before, now := time.Unix(1, 0), time.Unix(2, 0)
	current := &domain.Arrow{InstalledAt: before}

	assert.Equal(t, before, commands.AdvanceArrow{}.EmitEvent(current).InstalledAt)
	assert.Equal(t, now, commands.AdvanceArrow{InstalledAt: now}.EmitEvent(current).InstalledAt)
}
