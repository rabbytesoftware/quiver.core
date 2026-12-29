package commands

import (
	"fmt"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type AddArrow struct {
	Namespace      domain.Namespace
	ArrowMeta      domain.ArrowMeta
	Variables      []domain.Variable
	Netbridge      []netbridge.PortDef
	Targets        map[domain.OS]domain.Target
	Extending      domain.Extending
	Readme         string
	DirectInstall  bool
	SelectorKind   domain.SelectorKind
	Resolved       domain.Resolved
	Stars          *int
	StarsCheckedAt time.Time
	InstalledAt    time.Time
	Usage          *diskusage.Usage
	LastUsedAt     time.Time
	Available      *domain.Available
	Replaces       bool
}

func (c AddArrow) AggregateID() string {
	return c.Namespace.String()
}

func (c AddArrow) EventName() string {
	return "arrow.added." + c.Namespace.String()
}

func (c AddArrow) ShouldSnapshot() bool {
	return true
}

func (c AddArrow) Validate(
	current *domain.Arrow,
) error {
	if current != nil && !c.Replaces {
		return fmt.Errorf("add arrow: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c AddArrow) EmitEvent(
	_ *domain.Arrow,
) domain.Arrow {
	return domain.Arrow{
		Namespace:      c.Namespace,
		ArrowMeta:      c.ArrowMeta,
		Variables:      c.Variables,
		Netbridge:      c.Netbridge,
		Targets:        c.Targets,
		Extending:      c.Extending,
		Readme:         c.Readme,
		UserInstalled:  c.DirectInstall,
		SelectorKind:   c.SelectorKind,
		Resolved:       c.Resolved,
		Stars:          c.Stars,
		StarsCheckedAt: c.StarsCheckedAt,
		InstalledAt:    c.InstalledAt,
		Usage:          c.Usage,
		LastUsedAt:     c.LastUsedAt,
		Available:      c.Available,
	}
}
