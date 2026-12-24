package settle

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRetireLeft(
	t *testing.T,
) {
	broken := errors.New("disk full")
	names := []domain.Namespace{gained, dropped}
	pending := domainRuntime.DepSyncInfo{RemovedDeps: names[:1], LeftDeps: names[1:]}
	retried := []string{"uninstall " + dropped.String(), "reconcile badge"}
	tests := []struct {
		name    string
		pending domainRuntime.DepSyncInfo
		broken  map[string]error
		log     []string
		settled []domainRuntime.DepSyncInfo
	}{
		{name: "nothing is left", pending: domainRuntime.DepSyncInfo{RemovedDeps: names}},
		{
			name:    "what is left goes, what an update still touches stays",
			pending: pending,
			log:     retried,
			settled: []domainRuntime.DepSyncInfo{{RemovedDeps: names[:1], LeftDeps: []domain.Namespace{}}},
		},
		{
			name:    "it is still in the way",
			pending: pending,
			broken:  map[string]error{dropped.String(): broken},
			log:     retried,
			settled: []domainRuntime.DepSyncInfo{pending},
		},
		{name: "a catalog that can't be read", pending: pending, broken: map[string]error{"catalog": broken}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newDroppingFixture(tt.pending, tt.broken)
			uc := newUC(f.arrow, f.runtime, &mocks.MockGraph{})

			uc.settler.RetireLeft(context.Background())

			assert.Equal(t, tt.log, f.log.all())
			assert.Equal(t, tt.settled, f.settled)
			assert.False(t, uc.Settling(rollingRow))
		})
	}
}

func TestRetireLeft_WhileCoreStops_TouchesNothing(
	t *testing.T,
) {
	f := newDroppingFixture(domainRuntime.DepSyncInfo{LeftDeps: []domain.Namespace{dropped}}, nil)
	uc := newUC(f.arrow, f.runtime, &mocks.MockGraph{})
	require.NoError(t, uc.Drain(context.Background()))

	uc.settler.RetireLeft(context.Background())

	assert.Empty(t, f.log.all())
}
