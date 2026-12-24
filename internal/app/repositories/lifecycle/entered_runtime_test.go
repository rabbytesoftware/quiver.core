package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type begunRuntime struct {
	Runtime

	begun []string
}

func (b *begunRuntime) BeginService(
	context.Context,
	domain.Namespace,
) error {
	b.begun = append(b.begun, "service")
	return nil
}

func (b *begunRuntime) BeginInstall(
	context.Context,
	domainRuntime.RunOrder,
) error {
	b.begun = append(b.begun, "install")
	return nil
}

func (b *begunRuntime) BeginStop(
	context.Context,
	domain.Namespace,
) error {
	b.begun = append(b.begun, "stop")
	return nil
}

func (b *begunRuntime) BeginUninstall(
	context.Context,
	domain.Namespace,
	map[string]string,
) error {
	b.begun = append(b.begun, "uninstall")
	return nil
}

func TestEnteredRuntime_AHeldNameIsLeftAlone(
	t *testing.T,
) {
	const held, free = domain.Namespace("h/u/r@stable"), domain.Namespace("h/u/other@stable")
	runtime, names := &begunRuntime{}, hold.New()
	entered := &enteredRuntime{Runtime: runtime, names: names}
	letGo, err := names.Take(t.Context(), held)
	require.NoError(t, err)
	begin := func(ns domain.Namespace) []error {
		return []error{
			entered.BeginService(t.Context(), ns),
			entered.BeginInstall(t.Context(), domainRuntime.RunOrder{Namespace: ns}),
			entered.BeginStop(t.Context(), ns),
			entered.BeginUninstall(t.Context(), ns, nil),
		}
	}

	for _, err := range begin(held) {
		assert.ErrorIs(t, err, apperrors.ErrStateViolation)
	}
	assert.Equal(t, []error{nil, nil, nil, nil}, begin(free))
	letGo()
	assert.Equal(t, []error{nil, nil, nil, nil}, begin(held))

	assert.Equal(t, []string{"service", "install", "stop", "uninstall", "service", "install", "stop", "uninstall"}, runtime.begun)
}
