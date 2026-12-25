package steplist

import (
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0/internal/osmatch"
)

func StepList(
	steps step.StepList,
	os domain.OS,
) (step.StepList, error) {
	if steps == nil {
		return nil, nil
	}
	resolved := make(step.StepList, 0, len(steps))
	for i, s := range steps {
		r, err := resolveNamingIndex(i, s, os)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, r)
	}
	return resolved, nil
}

func resolveNamingIndex(
	i int,
	s step.Step,
	os domain.OS,
) (step.Step, error) {
	resolved, err := resolveStep(s, os)
	if err != nil {
		return nil, fmt.Errorf("step %d %q: %w", i, s.Title(), err)
	}
	return resolved, nil
}

func resolveStep(
	s step.Step,
	os domain.OS,
) (step.Step, error) {
	switch v := s.(type) {
	case step.RunStep:
		return resolveRunStep(v, os)
	case *step.RunStep:
		return resolveRunStep(*v, os)
	case step.FetchStep:
		return resolveFetchStep(v, os)
	case *step.FetchStep:
		return resolveFetchStep(*v, os)
	case step.ExtractStep:
		return resolveExtractStep(v, os)
	case *step.ExtractStep:
		return resolveExtractStep(*v, os)
	case step.PortableStep:
		return resolvePortableStep(v, os)
	case *step.PortableStep:
		return resolvePortableStep(*v, os)
	case step.SignalStep:
		return resolveSignalStep(v, os)
	case *step.SignalStep:
		return resolveSignalStep(*v, os)
	default:
		return s.Resolve(string(os)), nil
	}
}

func resolveRunStep(
	s step.RunStep,
	os domain.OS,
) (step.Step, error) {
	command, err := resolveField(s.Command, os, "command")
	if err != nil {
		return nil, err
	}
	elevated, err := resolveField(s.Elevated, os, "elevated")
	if err != nil {
		return nil, err
	}
	timeout, err := resolveField(s.Timeout, os, "timeout")
	if err != nil {
		return nil, err
	}

	s.Command = command
	s.Elevated = elevated
	s.Timeout = timeout
	return s, nil
}

func resolveFetchStep(
	s step.FetchStep,
	os domain.OS,
) (step.Step, error) {
	url, err := resolveField(s.URL, os, "url")
	if err != nil {
		return nil, err
	}
	to, err := resolveField(s.To, os, "to")
	if err != nil {
		return nil, err
	}
	checksum, err := resolveField(s.Checksum, os, "checksum")
	if err != nil {
		return nil, err
	}
	timeout, err := resolveField(s.Timeout, os, "timeout")
	if err != nil {
		return nil, err
	}

	s.URL = url
	s.To = to
	s.Checksum = checksum
	s.Timeout = timeout
	return s, nil
}

func resolveExtractStep(
	s step.ExtractStep,
	os domain.OS,
) (step.Step, error) {
	var err error
	s.From, s.To, s.Timeout, err = resolveFromToTimeout(s.From, s.To, s.Timeout, os)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func resolvePortableStep(
	s step.PortableStep,
	os domain.OS,
) (step.Step, error) {
	var err error
	s.From, s.To, s.Timeout, err = resolveFromToTimeout(s.From, s.To, s.Timeout, os)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func resolveFromToTimeout(
	from step.Overrideable[string],
	to step.Overrideable[string],
	timeout step.Overrideable[string],
	os domain.OS,
) (step.Overrideable[string], step.Overrideable[string], step.Overrideable[string], error) {
	var none step.Overrideable[string]

	from, err := resolveField(from, os, "from")
	if err != nil {
		return none, none, none, err
	}
	to, err = resolveField(to, os, "to")
	if err != nil {
		return none, none, none, err
	}
	timeout, err = resolveField(timeout, os, "timeout")
	if err != nil {
		return none, none, none, err
	}
	return from, to, timeout, nil
}

func resolveSignalStep(
	s step.SignalStep,
	os domain.OS,
) (step.Step, error) {
	signal, err := resolveField(s.Signal, os, "signal")
	if err != nil {
		return nil, err
	}
	timeout, err := resolveField(s.Timeout, os, "timeout")
	if err != nil {
		return nil, err
	}

	s.Signal = signal
	s.Timeout = timeout
	return s, nil
}

func resolveField[T any](
	o step.Overrideable[T],
	os domain.OS,
	field string,
) (step.Overrideable[T], error) {
	val, err := osmatch.Value(o, os)
	if err != nil {
		return step.Overrideable[T]{}, fmt.Errorf("%s: %w", field, err)
	}
	return step.Overrideable[T]{Default: val}, nil
}
