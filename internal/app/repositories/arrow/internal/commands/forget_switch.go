package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ForgetSwitch struct {
	Namespace domain.Namespace
}

func (c ForgetSwitch) AggregateID() string {
	return c.Namespace.String()
}

func (c ForgetSwitch) EventName() string {
	return "arrow.switch_forgotten." + c.Namespace.String()
}

func (c ForgetSwitch) ShouldSnapshot() bool {
	return true
}

func (c ForgetSwitch) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("forget switch: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c ForgetSwitch) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	next := *current
	next.SwitchedFrom = ""
	return next
}
