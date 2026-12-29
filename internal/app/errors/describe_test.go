package errors_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type description struct {
	code     string
	sentence string
	detail   map[string]any
}

func describe(
	err error,
) description {
	code, sentence, detail := apperrors.Describe(err)
	return description{code, sentence, detail}
}

func TestDescribe_NamedErrors(
	t *testing.T,
) {
	testCases := map[string]struct {
		err      error
		code     string
		sentence string
	}{
		"ErrServiceFailed": {apperrors.ErrServiceFailed, "service_failed", "a service of the arrow could not be started"},
		"ErrPortTaken":     {apperrors.ErrPortTaken, "port_taken", "port is already in use"},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, description{code: tc.code, sentence: tc.sentence}, describe(tc.err))
		})
	}
}

func TestDescribe_WrappedErrors(
	t *testing.T,
) {
	needed := []domain.Namespace{"github.com/acme/site@stable"}
	namespaces := map[string]any{"namespaces": []string{"github.com/acme/site@stable"}}
	testCases := []struct {
		name string
		err  error
		want description
	}{
		{
			"an error nobody named",
			errors.New("unexpected"),
			description{sentence: "internal error"},
		},
		{
			"an error without a code",
			fmt.Errorf("catalog: %w", apperrors.ErrNotFound),
			description{sentence: "internal error"},
		},
		{
			"a failed service wins over what made it fail",
			fmt.Errorf("%w: %w", apperrors.NewAffectedArrows(apperrors.ErrServiceFailed, needed), apperrors.ErrNotFound),
			description{
				code:     "service_failed",
				sentence: "a service of the arrow could not be started", detail: namespaces,
			},
		},
		{
			"no error",
			nil,
			description{sentence: "internal error"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, describe(tc.err))
		})
	}
}
