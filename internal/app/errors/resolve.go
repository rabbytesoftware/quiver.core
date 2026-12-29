package errors

import (
	"errors"
	"fmt"
	"slices"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
)

var appSentinels = []error{
	ErrNotFound,
	ErrAlreadyExists,
	ErrStateViolation,
	ErrMethodNotFound,
	ErrFetchFailed,
	ErrInvalidNamespace,
	ErrDependentsExist,
	ErrInvalidManifest,
	ErrPlatformNotSupported,
	ErrMissingVariable,
	ErrReservedVariable,
	ErrInvalidConfig,
	ErrExtensionNotAccepted,
}

func FromResolve(
	err error,
) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, ruleset.ErrNoSupportedPlatform):
		return fmt.Errorf("%w: %w", ErrPlatformNotSupported, err)
	case errors.Is(err, ruleset.ErrInvalidManifest):
		return fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	case errors.Is(err, manifoldresolver.ErrNotFound):
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	}

	if isClassified(err) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrFetchFailed, err)
}

func isClassified(
	err error,
) bool {
	return slices.ContainsFunc(appSentinels, func(sentinel error) bool {
		return errors.Is(err, sentinel)
	})
}

func FromRead(
	err error,
) error {
	if errors.Is(err, asynxModels.ErrNotFound) {
		return fmt.Errorf("row forgotten: %w", ErrNotFound)
	}
	return err
}

func FromExtensionFit(
	extension domain.Namespace,
	problems ruleset.RuleErrors,
) error {
	if len(problems) == 0 {
		return nil
	}
	named := make([]map[string]string, len(problems))
	for i, problem := range problems {
		named[i] = map[string]string{"field": problem.Field, "rule": problem.Rule, "message": problem.Message}
	}
	return NewAffectedArrows(ErrExtensionNotAccepted, []domain.Namespace{extension}).With("problems", named)
}
