package remnant_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/remnant"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type living map[domainRuntime.ProcessID]bool

func (l living) IsSameProcess(
	process domainRuntime.ProcessID,
) bool {
	return l[process]
}

func TestRequireEnded(
	t *testing.T,
) {
	left := domainRuntime.ProcessID{PID: 5000, Birth: "1"}
	row := &domainRuntime.ArrowRuntime{Unended: &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: left}}}
	tests := map[string]struct {
		row     *domainRuntime.ArrowRuntime
		readErr error
		living  living
		want    error
	}{
		"it still runs":           {row, nil, living{left: true}, apperrors.ErrProgramLeft},
		"it has ended":            {row, nil, living{}, nil},
		"its number is another's": {row, nil, living{{PID: 5000, Birth: "2"}: true}, nil},
		"nothing was left":        {&domainRuntime.ArrowRuntime{}, nil, nil, nil},
		"there is no row":         {nil, nil, nil, nil},
		"the row can't be read":   {nil, apperrors.ErrStateUnreadable, nil, apperrors.ErrStateUnreadable},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			require.ErrorIs(t, remnant.New(reading(tc.row, tc.readErr), tc.living).RequireEnded(t.Context(), "a/app@v1"), tc.want)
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
