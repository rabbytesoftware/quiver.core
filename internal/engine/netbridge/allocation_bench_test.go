package netbridge_test

import (
	"context"
	"strconv"
	"testing"

	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/require"

	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

func BenchmarkReserve_AThousandNumbersTaken(
	b *testing.B,
) {
	const first = 49152
	readModel := store.NewPortMemory()
	for port := first; port < first+1000; port++ {
		require.NoError(b, readModel.Save(b.Context(), ports.PortAllocation{Port: port, OwnerKey: strconv.Itoa(port), Name: "PORT"}))
	}
	nb, err := netbridge.New().
		WithEventStore(asynxstore.New()).
		WithSnapshotStore(asynxstore.NewSnapshots()).
		WithStore(readModel).
		WithForwarding(false).
		Build(b.Context())
	require.NoError(b, err)
	b.Cleanup(func() { _ = nb.Shutdown(context.Background()) })
	request := []domainNetbridge.PortRequest{{Name: "PORT", Protocol: domainNetbridge.ProtocolTCP}}

	for b.Loop() {
		require.NoError(b, nb.Reserve(b.Context(), "owner", request))
		require.NoError(b, nb.Release(b.Context(), "owner"))
	}
}
