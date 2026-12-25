package domain

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type StartBlock string

const (
	StartBlockNone     StartBlock = ""
	StartBlockNoTarget StartBlock = "no_target"
	StartBlockNoSteps  StartBlock = "no_steps"
	StartBlockNoApp    StartBlock = "no_app"
)

func (a Arrow) StartBlock(
	host OS,
) StartBlock {
	target, isMadeForHost := a.Targets[host]
	if !isMadeForHost {
		return StartBlockNoTarget
	}
	if len(target.Lifecycle.Execute) == 0 {
		return StartBlockNoSteps
	}
	isAppMissing := a.AppPlaced != nil && !*a.AppPlaced
	if isAppMissing && target.startsOnlyThroughApp(host) {
		return StartBlockNoApp
	}
	return StartBlockNone
}

func (t Target) startsOnlyThroughApp(
	host OS,
) bool {
	return slices.ContainsFunc(t.Lifecycle.Execute, func(
		s step.Step,
	) bool {
		return s.ExitOnFailure() && OpensApp(s, host)
	})
}
