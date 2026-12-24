package remnant_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/remnant"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type living map[int]int

func (l living) Living(
	process domainRuntime.Process,
) *domainRuntime.Process {
	member, lives := l[process.PID]
	if !lives {
		return nil
	}
	process.PID = member
	return &process
}

func TestRequireEnded(
	t *testing.T,
) {
	row := &domainRuntime.ArrowRuntime{Unended: domainRuntime.Processes{
		{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 5000, Birth: "1"}}},
		{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 6000, Birth: "1"}}},
	}}
	const ns = domain.Namespace("a/app@v1")
	tests := map[string]struct {
		row     *domainRuntime.ArrowRuntime
		readErr error
		living  living
		want    error
	}{
		"it still runs":             {row, nil, living{5000: 5000}, apperrors.NewProgramLeft(ns, 5000)},
		"only one it started lives": {row, nil, living{5000: 5001}, apperrors.NewProgramLeft(ns, 5001)},
		"the second one still runs": {row, nil, living{6000: 6000}, apperrors.NewProgramLeft(ns, 6000)},
		"both have ended":           {row, nil, living{}, nil},
		"nothing was left":          {&domainRuntime.ArrowRuntime{}, nil, nil, nil},
		"there is no row":           {nil, nil, nil, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, remnant.New(reading(tc.row, tc.readErr), tc.living).RequireEnded(t.Context(), ns))
		})
	}
}

func reading(
	row *domainRuntime.ArrowRuntime,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return row, err
	}
}

func TestRequireEnded_ARowThatCannotBeRead_IsAnError(
	t *testing.T,
) {
	err := remnant.New(reading(nil, apperrors.ErrStateUnreadable), living{}).RequireEnded(t.Context(), "a/app@v1")

	require.ErrorIs(t, err, apperrors.ErrStateUnreadable)
}
