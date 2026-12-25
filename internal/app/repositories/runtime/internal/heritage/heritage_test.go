package heritage_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/heritage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	left = domain.Namespace("github.com/user/repo@v1.0.0")
	heir = domain.Namespace("github.com/user/repo@nightly")
)

type rows struct {
	byName    map[domain.Namespace]*domainRuntime.ArrowRuntime
	readErr   error
	forgetErr error
	forgotten []domain.Namespace
}

func (r *rows) current(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return r.byName[ns], r.readErr
}

func (r *rows) forget(
	_ context.Context,
	ns domain.Namespace,
) error {
	r.forgotten = append(r.forgotten, ns)
	return r.forgetErr
}

func sending(
	sendErr error,
	sent *[]asynxModels.Command[domainRuntime.ArrowRuntime],
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	return &appMocks.AsynxRuntime{SendWaitFn: func(
		_ context.Context,
		cmd asynxModels.Command[domainRuntime.ArrowRuntime],
	) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
		*sent = append(*sent, cmd)
		return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
	}}
}

func row(
	ns domain.Namespace,
	state domain.ArrowState,
	lastRun string,
) *domainRuntime.ArrowRuntime {
	return &domainRuntime.ArrowRuntime{Ref: ns, State: state, LastReturn: &domainRuntime.Return{ExecutionID: lastRun}}
}

func TestInherit(
	t *testing.T,
) {
	ready := row(left, domain.ArrowStateReady, "run")
	inherits := []asynxModels.Command[domainRuntime.ArrowRuntime]{runtimecmds.InheritState{Namespace: heir, Left: *ready}}
	tests := map[string]struct {
		rows      rows
		sendErr   error
		want      error
		sent      []asynxModels.Command[domainRuntime.ArrowRuntime]
		forgotten []domain.Namespace
	}{
		"nothing was left": {},
		"it moves": {
			rows: rows{byName: map[domain.Namespace]*domainRuntime.ArrowRuntime{left: ready}},
			sent: inherits, forgotten: []domain.Namespace{left},
		},
		"cut off before the old one was forgotten": {
			rows:      rows{byName: map[domain.Namespace]*domainRuntime.ArrowRuntime{left: ready, heir: row(heir, domain.ArrowStateReady, "run")}},
			forgotten: []domain.Namespace{left},
		},
		"another one is installed there": {
			rows: rows{byName: map[domain.Namespace]*domainRuntime.ArrowRuntime{left: ready, heir: row(heir, domain.ArrowStateReady, "other")}},
			want: apperrors.ErrAlreadyExists,
		},
		"it can't be read": {rows: rows{readErr: assert.AnError}, want: assert.AnError},
		"it runs": {
			rows:    rows{byName: map[domain.Namespace]*domainRuntime.ArrowRuntime{left: ready}},
			sendErr: asynxModels.ErrValidation, want: apperrors.ErrStateViolation, sent: inherits,
		},
		"it can't be written": {
			rows:    rows{byName: map[domain.Namespace]*domainRuntime.ArrowRuntime{left: ready}},
			sendErr: assert.AnError, want: assert.AnError, sent: inherits,
		},
		"the old one can't be forgotten": {
			rows: rows{byName: map[domain.Namespace]*domainRuntime.ArrowRuntime{left: ready}, forgetErr: assert.AnError},
			want: assert.AnError, sent: inherits, forgotten: []domain.Namespace{left},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			var sent []asynxModels.Command[domainRuntime.ArrowRuntime]

			err := heritage.New(sending(tc.sendErr, &sent), tc.rows.current, tc.rows.forget).Inherit(t.Context(), left, heir)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.sent, sent)
			assert.Equal(t, tc.forgotten, tc.rows.forgotten)
		})
	}
}
