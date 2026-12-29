package domain

import "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"

type Target struct {
	Requirements Requirement       `json:"requirements"`
	Tools        []DependencyEdge  `json:"tools"`
	Services     []DependencyEdge  `json:"services"`
	Exports      map[string]string `json:"exports"`
	Lifecycle    TargetLifecycle   `json:"lifecycle"`
	Methods      map[string]Method `json:"methods"`
	Expose       Expose            `json:"expose"`
}

func (t Target) StepsByField() map[string]step.StepList {
	fields := map[string]step.StepList{
		"lifecycle.install":   t.Lifecycle.Install,
		"lifecycle.update":    t.Lifecycle.Update,
		"lifecycle.execute":   t.Lifecycle.Execute,
		"lifecycle.stop":      t.Lifecycle.Stop,
		"lifecycle.uninstall": t.Lifecycle.Uninstall,
	}
	for name, method := range t.Methods {
		fields["methods."+name] = method.Steps
	}
	return fields
}
