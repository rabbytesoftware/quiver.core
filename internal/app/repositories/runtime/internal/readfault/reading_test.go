package readfault_test

import (
	"context"
	"errors"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/readfault"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type answering struct {
	asynx.Asynx[domainRuntime.ArrowRuntime]
	err error
}

func (a answering) Get(
	context.Context,
	string,
) (domainRuntime.ArrowRuntime, error) {
	return domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, a.err
}

func TestReading_Get_NamesTheOneThatCannotBeRead(
	t *testing.T,
) {
	garbled := errors.New("garbled")
	unreadable := map[string]any{"namespaces": []string{"github.com/u/app@v1"}}
	tests := map[string]struct {
		err    error
		want   error
		detail map[string]any
	}{
		"it can be read":       {nil, nil, nil},
		"it never ran":         {asynxModels.ErrNotFound, asynxModels.ErrNotFound, nil},
		"the caller has left":  {context.Canceled, context.Canceled, nil},
		"it can't be decoded":  {garbled, apperrors.ErrStateUnreadable, unreadable},
		"and the reason stays": {garbled, garbled, unreadable},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			runtime, err := readfault.Reading(answering{err: tc.err}).Get(t.Context(), "github.com/u/app@v1")

			assert.Equal(t, domain.ArrowStateReady, runtime.State)
			assert.ErrorIs(t, err, tc.want)
			_, _, detail := apperrors.Describe(err)
			assert.Equal(t, tc.detail, detail)
		})
	}
}
