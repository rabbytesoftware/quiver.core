package errors

import (
	"errors"
	"slices"
)

func Describe(
	err error,
) (code, sentence string, detail map[string]any) {
	named := namedErrorOf(err)
	return named.code, sentenceOf(named, err), detailOf(err)
}

func namedErrorOf(
	err error,
) namedError {
	table := namedErrors()
	position := slices.IndexFunc(table, func(named namedError) bool { return errors.Is(err, named.cause) })
	if position < 0 {
		return namedError{sentence: constantSentence("internal error")}
	}
	return table[position]
}

func namedErrors() []namedError {
	return []namedError{
		{ErrServiceFailed, CodeServiceFailed, nil},
		{ErrPortTaken, CodePortTaken, portTakenSentence},
	}
}

func sentenceOf(
	named namedError,
	err error,
) string {
	if named.sentence == nil {
		return named.cause.Error()
	}
	return named.sentence(err)
}

func constantSentence(
	text string,
) func(error) string {
	return func(error) string {
		return text
	}
}

func portTakenSentence(
	err error,
) string {
	if taken, ok := errors.AsType[*PortTakenError](err); ok {
		return taken.Error()
	}
	return ErrPortTaken.Error()
}

func detailOf(
	err error,
) map[string]any {
	if detailed, ok := errors.AsType[detailedError](err); ok {
		return detailed.Detail()
	}
	return nil
}
