package errors

import (
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type FamilyBusyError struct {
	op    string
	by    domain.Namespace
	doing domain.ArrowState
}

func NewFamilyBusy(
	op string,
	by domain.Namespace,
	doing domain.ArrowState,
) *FamilyBusyError {
	return &FamilyBusyError{op: op, by: by, doing: doing}
}

func (e *FamilyBusyError) Error() string {
	return fmt.Sprintf("cannot %s: %s is %s", e.op, e.by, e.doing)
}

func (e *FamilyBusyError) IsLeaving() bool {
	return e.doing == domain.ArrowStateUninstalling
}

func (e *FamilyBusyError) Unwrap() error {
	return ErrStateViolation
}

func (e *FamilyBusyError) Detail() map[string]any {
	return map[string]any{"namespaces": []string{e.by.String()}}
}
