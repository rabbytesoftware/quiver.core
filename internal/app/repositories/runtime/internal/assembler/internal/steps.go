package assemblerinternal

import (
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func StepsForMethod(
	arrow *domain.Arrow,
	host domain.OS,
	method string,
) ([]domainStep.Step, []domain.ArrowState, error) {
	target := arrow.Targets[host]
	switch method {
	case domain.MethodInstall:
		return installSteps(target), nil, nil
	case domain.MethodUninstall:
		return target.Lifecycle.Uninstall, nil, nil
	case domain.MethodUpdate:
		return updateSteps(target), nil, nil
	case domain.MethodExecute:
		return executeSteps(arrow, host)
	case domain.MethodStop:
		return stopSteps(target)
	default:
		return customSteps(target, method)
	}
}

func installSteps(
	target domain.Target,
) []domainStep.Step {
	dependencies := domainStep.NewDependenciesStep("Resolve dependencies")
	return append([]domainStep.Step{dependencies}, target.Lifecycle.Install...)
}

func updateSteps(
	target domain.Target,
) []domainStep.Step {
	if len(target.Lifecycle.Update) == 0 {
		return target.Lifecycle.Install
	}
	return target.Lifecycle.Update
}

func executeSteps(
	arrow *domain.Arrow,
	host domain.OS,
) ([]domainStep.Step, []domain.ArrowState, error) {
	if err := refuseStart(arrow, host); err != nil {
		return nil, nil, err
	}
	return arrow.Targets[host].Lifecycle.Execute, nil, nil
}

func stopSteps(
	target domain.Target,
) ([]domainStep.Step, []domain.ArrowState, error) {
	if len(target.Lifecycle.Stop) == 0 {
		return nil, nil, methodNotFound()
	}
	return target.Lifecycle.Stop, nil, nil
}

func customSteps(
	target domain.Target,
	method string,
) ([]domainStep.Step, []domain.ArrowState, error) {
	custom := target.Methods[method]
	if len(custom.Steps) == 0 {
		return nil, nil, methodNotFound()
	}
	return custom.Steps, custom.AvailableIn, nil
}

func methodNotFound() error {
	return fmt.Errorf("stepsForMethod: %w", apperrors.ErrMethodNotFound)
}
