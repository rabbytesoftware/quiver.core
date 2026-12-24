package dto

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type ArrowRuntimeDTO struct {
	Namespace      string        `json:"namespace" yaml:"namespace"`
	State          string        `json:"state" yaml:"state"`
	ActiveRun      *RunRecordDTO `json:"active_run,omitempty" yaml:"active_run,omitempty"`
	LastReturn     *ReturnDTO    `json:"last_return,omitempty" yaml:"last_return,omitempty"`
	SideRun        *RunRecordDTO `json:"side_run,omitempty" yaml:"side_run,omitempty"`
	LastSideReturn *ReturnDTO    `json:"last_side_return,omitempty" yaml:"last_side_return,omitempty"`
	Settling       bool          `json:"settling,omitempty" yaml:"settling,omitempty"`
}

func ArrowRuntimeDTOFrom(
	rt domainRuntime.ArrowRuntime,
) ArrowRuntimeDTO {
	return ArrowRuntimeDTO{
		Namespace:      string(rt.Ref),
		State:          string(rt.State),
		ActiveRun:      RunRecordDTOFrom(rt.Execution),
		LastReturn:     ReturnDTOFrom(rt.LastReturn),
		SideRun:        RunRecordDTOFrom(rt.SideRun),
		LastSideReturn: ReturnDTOFrom(rt.LastSideReturn),
	}
}
