package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type RefreshManifest struct {
	Namespace domain.Namespace
	ArrowMeta domain.ArrowMeta
	Variables []domain.Variable
	Netbridge []netbridge.PortDef
	Targets   map[domain.OS]domain.Target
	Extending domain.Extending
	Readme    string
	Installed *domain.Resolved
}

func (c RefreshManifest) AggregateID() string {
	return c.Namespace.String()
}

func (c RefreshManifest) EventName() string {
	return "arrow.manifest_refreshed." + c.Namespace.String()
}

func (c RefreshManifest) ShouldSnapshot() bool {
	return true
}

func (c RefreshManifest) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("refresh manifest: %w", asynxModels.ErrValidation)
	}
	if c.Installed != nil && (current.Available != nil || current.Resolved != *c.Installed) {
		return fmt.Errorf("refresh manifest: the row moved on: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c RefreshManifest) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	next := *current
	next.ArrowMeta = c.ArrowMeta
	next.Variables = c.Variables
	next.Netbridge = c.Netbridge
	next.Targets = c.Targets
	next.Extending = c.Extending
	next.Readme = c.Readme
	return next
}
