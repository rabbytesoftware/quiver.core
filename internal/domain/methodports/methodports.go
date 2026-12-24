package methodports

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/domain/stepreferences"
)

func MethodPorts(
	arrow domain.Arrow,
	target domain.Target,
	method string,
) (ports []netbridge.PortDef) {
	if method == domain.MethodExecute {
		return executePorts(arrow, target)
	}
	names := stepreferences.StepReferences(stepsOf(target, method))
	for _, port := range arrow.Netbridge {
		if _, named := names[port.Name]; named {
			ports = append(ports, port)
		}
	}
	return ports
}

func executePorts(
	arrow domain.Arrow,
	target domain.Target,
) (ports []netbridge.PortDef) {
	own := stepreferences.StepReferences(slices.Concat(
		target.Lifecycle.Install,
		target.Lifecycle.Update,
		target.Lifecycle.Execute,
	))
	custom := stepreferences.StepReferences(customSteps(target))
	for _, port := range arrow.Netbridge {
		_, ownNamed := own[port.Name]
		_, customNamed := custom[port.Name]
		if ownNamed || !customNamed {
			ports = append(ports, port)
		}
	}
	return ports
}

func customSteps(
	target domain.Target,
) (steps step.StepList) {
	for _, method := range target.Methods {
		steps = append(steps, method.Steps...)
	}
	return steps
}

func stepsOf(
	target domain.Target,
	method string,
) step.StepList {
	switch method {
	case domain.MethodInstall:
		return target.Lifecycle.Install
	case domain.MethodUpdate:
		return updateSteps(target.Lifecycle)
	case domain.MethodStop:
		return target.Lifecycle.Stop
	case domain.MethodUninstall:
		return target.Lifecycle.Uninstall
	default:
		return target.Methods[method].Steps
	}
}

func updateSteps(
	lifecycle domain.TargetLifecycle,
) step.StepList {
	if len(lifecycle.Update) == 0 {
		return lifecycle.Install
	}
	return lifecycle.Update
}
