package retirement

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const library = domain.Namespace("github.com/acme/library@stable")

type record struct {
	calls    []string
	refused  map[string]error
	isNeeded bool
}

func (r *record) note(
	call string,
) error {
	r.calls = append(r.calls, call)
	return r.refused[call]
}

func (r *record) BeginStop(
	context.Context,
	domain.Namespace,
) error {
	return r.note("stop")
}

func (r *record) BeginUninstall(
	context.Context,
	domain.Namespace,
	map[string]string,
) error {
	return r.note("uninstall")
}

func (r *record) NeedsParent(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return r.isNeeded, r.refused["needs"]
}

func (r *record) RetireUnneeded(
	ctx context.Context,
	_ domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
	leave func(
		ctx context.Context,
	) error,
) error {
	unneeded, err := isUnneeded(ctx)
	if err != nil || !unneeded {
		return err
	}
	return leave(ctx)
}

func (r *record) withdraw(
	context.Context,
	domain.Namespace,
) error {
	return r.note("withdraw")
}

func (r *record) retirement() *Retirement {
	return New(r, r, r, r.withdraw)
}

func unneeded(
	context.Context,
) (bool, error) {
	return true, nil
}

func TestIsWanted(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		arrow domain.Arrow
		now   record
		want  bool
		err   error
	}{
		{"the person asked for it", domain.Arrow{UserInstalled: true}, record{}, true, nil},
		{"an extension needs it", domain.Arrow{}, record{isNeeded: true}, true, nil},
		{"nobody does", domain.Arrow{}, record{}, false, nil},
		{"that cannot be read", domain.Arrow{}, record{refused: map[string]error{"needs": assert.AnError}}, false, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			wanted, err := tc.now.retirement().IsWanted(t.Context(), tc.arrow)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, wanted)
		})
	}
}

func TestRetire(
	t *testing.T,
) {
	refusing := func(call string) map[string]error { return map[string]error{call: assert.AnError} }
	testCases := []struct {
		name    string
		state   domain.ArrowState
		refused map[string]error
		want    []string
		err     error
	}{
		{"one that is ready", domain.ArrowStateReady, nil, []string{"withdraw", "uninstall"}, nil},
		{"one that is leaving", domain.ArrowStateUninstalling, nil, nil, nil},
		{"one that runs", domain.ArrowStateRunning, nil, []string{"stop"}, apperrors.ErrArrowRunning},
		{"one that is stopping", domain.ArrowStateStopping, nil, nil, apperrors.ErrArrowRunning},
		{"one that can't be stopped", domain.ArrowStateRunning, refusing("stop"), []string{"stop"}, assert.AnError},
		{"one whose job can't be withdrawn", domain.ArrowStateReady, refusing("withdraw"), []string{"withdraw"}, assert.AnError},
		{"one that can't leave", domain.ArrowStateReady, refusing("uninstall"), []string{"withdraw", "uninstall"}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := &record{refused: tc.refused}

			err := now.retirement().Retire(t.Context(), library, tc.state, unneeded)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, now.calls)
		})
	}
}
