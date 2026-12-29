package manifold_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

type refusingHost struct {
	manifold.Manifold
	refs      error
	manifests error
	asked     []string
}

func (h *refusingHost) Snapshot(
	context.Context,
	domain.Namespace,
) (domain.RefSnapshot, error) {
	h.asked = append(h.asked, "refs")
	return domain.RefSnapshot{}, h.refs
}

func (h *refusingHost) ResolveFoundArrow(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	h.asked = append(h.asked, "manifest")
	return nil, nil, "", h.manifests
}

func TestPatient_HostThatAsksToWait_IsLeftAloneUntilThen(
	t *testing.T,
) {
	busy := &resolver.HostBusyError{RetryAfter: time.Hour}
	testCases := []struct {
		name  string
		host  *refusingHost
		asked []string
		left  time.Duration
	}{
		{name: "for refs", host: &refusingHost{refs: busy}, asked: []string{"refs"}, left: time.Hour},
		{name: "for manifests", host: &refusingHost{manifests: busy}, asked: []string{"refs", "manifest"}, left: time.Hour},
		{name: "for no time it names", host: &refusingHost{refs: &resolver.HostBusyError{}}, asked: []string{"refs"}, left: time.Minute},
		{name: "another failure stops nobody", host: &refusingHost{refs: errors.New("reset")}, asked: []string{"refs", "manifest", "refs", "manifest"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			p := manifold.NewPatient(tc.host)
			for _, ns := range []domain.Namespace{"github.com/u/one", "github.com/u/two@main"} {
				_, _ = p.Snapshot(context.Background(), ns)
				_, _, _, _ = p.ResolveFoundArrow(context.Background(), ns)
			}

			assert.Equal(t, tc.asked, tc.host.asked)
			assert.InDelta(t, tc.left, waitIn(p.StillAsked("github.com/u/three")), float64(time.Second))
			require.NoError(t, p.StillAsked("gitlab.com/u/one"))
		})
	}
}

func waitIn(
	answer error,
) time.Duration {
	busy, isBusy := errors.AsType[*resolver.HostBusyError](answer)
	if !isBusy {
		return 0
	}
	return busy.RetryAfter
}
