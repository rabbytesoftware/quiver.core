package extensionfit

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit/internal/ownfolder"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit/internal/wildcard"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func neverAllowed(
	s step.Step,
	ports []string,
) []Problem {
	switch written := s.(type) {
	case step.RunStep:
		return neverInRun(written)
	case step.FetchStep:
		return outside(ports, written.To.Default)
	case step.ExtractStep:
		return outside(ports, written.From.Default, written.To.Default)
	case step.PortableStep:
		return outside(ports, written.From.Default, written.To.Default)
	case step.SignalStep:
		return nil
	default:
		return []Problem{{Rule: RuleStepNotAllowed, Text: s.Title()}}
	}
}

func neverInRun(
	run step.RunStep,
) (problems []Problem) {
	if run.Elevated.Default {
		problems = append(problems, Problem{Rule: RuleElevatedNotAllowed, Text: run.Command.Default})
	}
	if run.UI != nil {
		problems = append(problems, Problem{Rule: RuleUINotAllowed, Text: run.Command.Default})
	}
	return problems
}

func outside(
	ports []string,
	paths ...string,
) (problems []Problem) {
	names := append([]string{domain.VarRef, domain.VarPlatform, domain.VarArrowNamespace}, ports...)
	for _, path := range paths {
		if ownfolder.IsInside(path, names) {
			continue
		}
		problems = append(problems, Problem{Rule: RuleOutsideFolder, Text: path})
	}
	return problems
}

func withoutText(
	s step.Step,
	rule domain.StepRule,
	ports []string,
) []Problem {
	switch written := s.(type) {
	case step.RunStep:
		return unlisted(RuleRunNotAllowed, rule.Run, written.Command.Default, ports)
	case step.FetchStep:
		return unlisted(RuleFetchNotAllowed, rule.Fetch, written.URL.Default, ports)
	default:
		return nil
	}
}

func unlisted(
	refusal string,
	texts []string,
	written string,
	ports []string,
) []Problem {
	names := append(domain.ReservedVariableNames(), ports...)
	fits := func(text string) bool { return wildcard.Wildcard(text, written, names) }
	if slices.ContainsFunc(texts, fits) {
		return nil
	}
	return []Problem{{Rule: refusal, Text: written}}
}
