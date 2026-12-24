package extensionfit

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func neverAllowed(
	s step.Step,
	isInside func(path string) bool,
) []Problem {
	switch written := s.(type) {
	case step.RunStep:
		return neverInRun(written)
	case step.FetchStep:
		return outside(isInside, written.To.Default)
	case step.ExtractStep:
		return outside(isInside, written.From.Default, written.To.Default)
	case step.PortableStep:
		return outside(isInside, written.From.Default, written.To.Default)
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
	isInside func(path string) bool,
	paths ...string,
) (problems []Problem) {
	for _, path := range paths {
		if isInside(path) {
			continue
		}
		problems = append(problems, Problem{Rule: RuleOutsideFolder, Text: path})
	}
	return problems
}

func withoutText(
	s step.Step,
	rule domain.StepRule,
	fits func(
		text string,
		written string,
	) bool,
) []Problem {
	switch written := s.(type) {
	case step.RunStep:
		return unlisted(RuleRunNotAllowed, rule.Run, written.Command.Default, fits)
	case step.FetchStep:
		return unlisted(RuleFetchNotAllowed, rule.Fetch, written.URL.Default, fits)
	default:
		return nil
	}
}

func unlisted(
	refusal string,
	texts []string,
	written string,
	fits func(
		text string,
		written string,
	) bool,
) []Problem {
	if slices.ContainsFunc(texts, func(text string) bool { return fits(text, written) }) {
		return nil
	}
	return []Problem{{Rule: refusal, Text: written}}
}
