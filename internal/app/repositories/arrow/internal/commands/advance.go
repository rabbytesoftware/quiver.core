package commands

import (
	"fmt"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type AdvanceArrow struct {
	Namespace          domain.Namespace
	ArrowMeta          domain.ArrowMeta
	Variables          []domain.Variable
	Netbridge          []netbridge.PortDef
	Targets            map[domain.OS]domain.Target
	Extends            *domain.Extends
	Extensions         []domain.ExtensionType
	Readme             string
	Resolved           domain.Resolved
	KeepNewerAvailable bool
	InstalledAt        time.Time
	Usage              *diskusage.Usage
}

func (c AdvanceArrow) AggregateID() string {
	return c.Namespace.String()
}

func (c AdvanceArrow) EventName() string {
	return "arrow.advanced." + c.Namespace.String()
}

func (c AdvanceArrow) ShouldSnapshot() bool {
	return true
}

func (c AdvanceArrow) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("advance arrow: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c AdvanceArrow) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	next := *current
	next.ArrowMeta = c.ArrowMeta
	next.Variables = c.Variables
	next.Netbridge = c.Netbridge
	next.Targets = c.Targets
	next.Extends = c.Extends
	next.Extensions = c.Extensions
	next.Readme = c.Readme
	next.Resolved = c.Resolved
	if !c.InstalledAt.IsZero() {
		next.InstalledAt = c.InstalledAt
	}
	if c.Usage != nil && !next.InstalledAt.IsZero() {
		next.Usage = c.Usage
	}
	if !c.KeepNewerAvailable || c.names(next.Available) {
		next.Available = nil
	}
	return next
}

func (c AdvanceArrow) names(
	available *domain.Available,
) bool {
	return available == nil || (available.Ref == c.Resolved.Ref && available.Commit == c.Resolved.Commit)
}
